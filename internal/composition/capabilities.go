package composition

import (
	"context"
	"infradesktop/internal/adapters/atlasclient"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/radio"
	"os"
	"time"
)

func mountCapabilities(server *ipc.Server, service *access.Service, store *storage.Store, mode Mode) error {
	provider := vault.Provider(vault.Systemd)
	if path := os.Getenv("INFRADESKTOP_DEV_VAULT_KEY"); path != "" && devVaultEnabled == "true" {
		provider = func() ([]byte, error) { return vault.ReadKey(path) }
	}
	registry := routerssh.NewRegistry()
	server.StartBackground(func(ctx context.Context) {
		<-ctx.Done()
		registry.Close()
	})
	var pulseReader inventory.PulseReader
	if mode == ModeCollector {
		inv := newInventory(service, store, provider, registry)
		limits := collectionLimits{ping: make(chan struct{}, 16), dial: make(chan struct{}, 4), contact: make(chan struct{}, 2),
			registration: make(chan struct{}, 4)}
		rounds := &collectorRounds{companies: make(map[string]companyRounds)}
		pulseReader = rounds
		server.SetCollectorPending(rounds.PendingCount)
		inv.Pulse, inv.Live = rounds, collectorLive{rounds}
		enlace := radio.NewEnlaceState()
		ipc.AttachEquipment(server, composeEquipmentHandler(service, store, inv, radio.NewWithEnlaceState(inv, enlace)))
		server.AttachConfig(newConfig(service, store, provider, registry))
		atlasHistory := atlasclient.NewCallHistory()
		ipc.AttachAtlas(server, &atlasclient.Service{
			Store: store, Vault: vault.New(provider), History: atlasHistory, CollectorVersion: ipc.ProductVersion,
		})
		collection := companyCollection{
			auth: service, provider: provider, registry: registry,
			interactive: inv, limits: limits, atlasHistory: atlasHistory, enlace: enlace,
		}
		server.StartBackground(func(ctx context.Context) { rounds.run(ctx, store, collection.start) })
	} else {
		ipc.AttachEquipment(server, composeLiveEquipment(server, service, store, provider, registry))
		composeConfig(server, service, store, provider, registry)
	}
	ipc.AttachEvents(server, store)
	ipc.AttachMonitoringSeries(server, store)
	ipc.AttachAIDiag(server, store.AIDiagStore(vault.New(provider)), "/usr/bin/infradesktop")
	ipc.AttachDeviceLog(server, store, routerssh.NewDeviceLogReader(store, vault.New(provider), registry))
	return composeInspect(server, store, registry, vault.New(provider), pulseReader)
}

func composeInspect(
	server *ipc.Server, store *storage.Store, registry *routerssh.Registry, v equipment.Vault, pulseReader inventory.PulseReader,
) error {
	hooks := ipc.InspectHooks{
		RadioCurrent: store.RadioCurrent, ProbeStore: store, ProbeVault: v, Registry: registry,
		Conns: func() []ipc.InspectConn {
			snaps := registry.Snapshots()
			out := make([]ipc.InspectConn, 0, len(snaps))
			for _, s := range snaps {
				var fs *ipc.InspectFirstSample
				if s.FirstSample != nil {
					fs = &ipc.InspectFirstSample{
						Scope: s.FirstSample.Scope, Source: s.FirstSample.Source,
						ElapsedMS: s.FirstSample.ElapsedMS, At: s.FirstSample.At,
					}
				}
				out = append(out, ipc.InspectConn{
					FirstSample: fs, DeviceID: s.DeviceID, OpenedAt: s.OpenedAt,
					ActiveChannels: s.ActiveChannels, Reopens: s.Reopens,
					ReopenReason: s.ReopenReason, LastError: string(s.LastError),
					LastErrorAt: s.LastErrorAt, Open: s.Open, Serialized: s.Serialized,
				})
			}
			return out
		},
		RecordFirstSample: registry.RecordFirstSample,
		AccountName: func(ctx context.Context) string {
			st, code := store.Read(ctx)
			if code == access.OK && st.Account != nil {
				return st.Account.Name
			}
			return ""
		},
		ActiveCompany: func(ctx context.Context) (string, string) {
			st, code := store.Read(ctx)
			if code != access.OK || st.Account == nil || st.Account.Profile == "" {
				return "", ""
			}
			for _, c := range st.Companies {
				if c.ID == st.Account.Profile {
					return c.ID, c.Name
				}
			}
			return st.Account.Profile, ""
		},
		AtlasPreview: atlasPreviewHook(store, pulseReader),
		DBStats:      store.InspectDBStats,
	}
	ipc.AttachInspect(server, hooks)
	return ipc.AttachConsole(server, hooks, store.RecordTerminal)
}

func atlasPreviewHook(
	store *storage.Store, pulseReader inventory.PulseReader,
) func(context.Context, string) (*ipc.InspectAtlasPreview, equipment.Code) {
	return func(ctx context.Context, company string) (*ipc.InspectAtlasPreview, equipment.Code) {
		now := time.Now().UTC()
		src, code := store.ReadAtlasSource(ctx, company, now.Add(-atlassync.EventRetention))
		if code != equipment.OK {
			return nil, code
		}
		if pulseReader != nil {
			if snap, ok := pulseReader.Snapshot(company, now); ok {
				for i := range src.Devices {
					d := &src.Devices[i]
					if status, exists := snap.Devices[d.Device.ID]; exists && status.Address == d.Device.Address {
						d.PresenceState = string(status.State)
					}
				}
			}
		}
		preview, err := ipc.BuildAtlasPreview(now, src)
		if err != nil {
			return nil, equipment.Unavailable
		}
		return preview, equipment.OK
	}
}
