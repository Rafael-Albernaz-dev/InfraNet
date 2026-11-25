package composition

import (
	"context"
	"log"
	"time"

	"infradesktop/internal/adapters/importfile"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/monitoring"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/modules/radio"
)

type equipmentHost struct {
	server   *ipc.Server
	registry *routerssh.Registry
}

func composeEquipment(
	service *access.Service, store *storage.Store, provider vault.Provider,
	collector *pulse.Collector, reader *pulse.ReadCollector, host ...equipmentHost,
) *equipment.Service {
	var server *ipc.Server
	var reg *routerssh.Registry
	if len(host) > 0 {
		server, reg = host[0].server, host[0].registry
	}
	mon := monitoring.New(service, store)
	inv := inventory.New(service, store, vault.New(provider), routerssh.Adapter{Registry: reg}, equipmentIDs{}, time.Now)
	inv.Pulse = collector
	rad := radio.New(inv)
	if server != nil && reader == nil {
		reader = composeLiveReaderWithRegistry(server, liveInventory{access: service, store: store, follow: rad.FollowEnlaceSessions},
			vault.New(provider), collector, reg, inv)
	}
	inv.Live = reader
	inv.Parser, inv.Digester = importfile.Parser{}, importfile.Parser{}
	if server != nil {
		composeFirstContacts(server, service, inv, collector)
		server.StartBackground(func(ctx context.Context) {
			rad.RunEnlace(ctx, func() (string, bool) { return service.ActiveProfile(ctx) })
		})
		server.StartBackground(func(ctx context.Context) {
			rad.RunAPRegistration(ctx, func() (string, bool) { return service.ActiveProfile(ctx) }, logScheduledAPRegistration)
		})
	}
	ppp := pppoe.New(inv, mon)
	ppp.APRegistration = rad.EnsureAPRegistration
	return &equipment.Service{Handler: radio.NewComposite(inv, ppp, rad, mon)}
}

func logScheduledAPRegistration(device string, duration time.Duration, code equipment.Code) {
	log.Printf("radio event=scheduled_registration device=%s duration_ms=%d code=%s", device, duration.Milliseconds(), code)
}
