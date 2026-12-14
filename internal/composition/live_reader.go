package composition

import (
	"context"
	"log"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/pulse"
)

type liveStore interface {
	equipment.Store
	ReadPPTarget(context.Context, string, string, bool) (equipment.PPTarget, equipment.Code)
	RadioCurrent(context.Context, string, string) (*equipment.RadioReading, *equipment.RadioProfile, equipment.Code)
}
type liveInventory struct {
	access    activeProfile
	store     liveStore
	dialSlots chan struct{}
	follow    func(context.Context, string, []equipment.EnlaceSession) equipment.Code
}

func (i liveInventory) ReadTargets(ctx context.Context) (string, []pulse.ReadTarget, bool) {
	profile, ok := i.access.ActiveProfile(ctx)
	if !ok {
		return "", nil, false
	}
	state, code := i.store.ReadEquipment(ctx, profile)
	if code != equipment.OK {
		return "", nil, false
	}
	credentials := map[string]uint64{}
	for _, c := range state.Credentials {
		credentials[c.Metadata.ID] = c.Metadata.Revision
	}
	targets := []pulse.ReadTarget{}
	for _, d := range state.Devices {
		revision, exists := credentials[d.CredentialID]
		if !exists || !i.eligible(ctx, profile, d) {
			continue
		}
		policy := state.ResolvePulsePolicy(d.ID, d.GroupID).Effective
		targets = append(targets, pulse.ReadTarget{ID: d.ID, Role: d.Role, ReadSeconds: policy.ReadSeconds,
			Stamp: pulse.ReadStamp(profile, equipment.PPConnection(d), d.Revision, revision)})
	}
	return profile, targets, true
}

// eligibleNow rechecks with the same device projection ReadTargets used: the dial
// target from ReadPPTarget carries no saved Result, so an AP admitted by its
// RouterOS family would otherwise be refused on every dial.
func (i liveInventory) eligibleNow(ctx context.Context, profile, id string) bool {
	state, code := i.store.ReadEquipment(ctx, profile)
	if code != equipment.OK {
		return false
	}
	for _, d := range state.Devices {
		if d.ID == id {
			return i.eligible(ctx, profile, d)
		}
	}
	return false
}
func (i liveInventory) eligible(ctx context.Context, profile string, d equipment.Device) bool {
	if !equipment.CollectionActive(d) || d.Transport != equipment.TransportSSH || d.CredentialID == "" || d.Fingerprint == "" {
		return false
	}
	switch d.Role {
	case equipment.RoleConcentrator:
		return true
	case equipment.RoleAP:
		if d.Result != nil && (d.Result.Family == equipment.RouterFamilyV6 || d.Result.Family == equipment.RouterFamilyV7) {
			return true
		}
		// ignored: Eligibility uses the confirmed profile, not the saved reading.
		_, p, code := i.store.RadioCurrent(ctx, profile, d.ID)
		return code == equipment.OK && p != nil && p.Confirmed && p.Family == equipment.RadioRouterOSWirelessV6
	default:
		return false
	}
}

type liveDialer struct {
	inventory liveInventory
	vault     equipment.Vault
	registry  *routerssh.Registry
	clock     *inventory.Service
	ping      *pulse.Collector
}

func (d liveDialer) Dial(ctx context.Context, want pulse.ReadTarget) (pulse.ReadSession, pulse.ReadFault) {
	profile, ok := d.inventory.access.ActiveProfile(ctx)
	if !ok {
		return nil, pulse.ReadLost
	}
	target, code := d.inventory.store.ReadPPTarget(ctx, profile, want.ID, true)
	if code != equipment.OK || target.Company != profile {
		return nil, pulse.ReadLost
	}
	actual := pulse.ReadStamp(profile, equipment.PPConnection(target.Device), target.Device.Revision, target.Credential.Metadata.Revision)
	if actual != want.Stamp || target.Device.Role != want.Role || !d.inventory.eligibleNow(ctx, profile, want.ID) {
		return nil, pulse.ReadLost
	}
	if store, ok := d.inventory.store.(pulseReadHealthStore); ok &&
		store.IsReadCredentialRefused(ctx, profile, target.Device.ID, target.Credential.Metadata.Revision) {
		return nil, pulse.ReadRefused
	}
	if !d.vault.Ready(target.Installation, target.Company, target.Wrapped) {
		return nil, pulse.ReadLost
	}
	secret, code := d.vault.Open(target.Installation, target.Company, target.Credential.Metadata.ID,
		target.Credential.Metadata.Revision, target.Credential.Envelope, target.Wrapped)
	if code != equipment.OK {
		return nil, pulse.ReadLost
	}
	started := time.Now()
	session, fault := d.openLive(ctx, target, secret)
	secret = ""
	if fault == pulse.ReadOK {
		return &identityReadSession{
			ReadSession: session, inventory: d.inventory, profile: profile, target: target, clock: d.clock, ping: d.ping,
		}, fault
	}
	recordLiveReadFailure(ctx, d.inventory.store, d.ping, liveReadFailure{
		profile: profile, target: target, started: started, fault: fault,
	})
	return session, fault
}
func (d liveDialer) openLive(ctx context.Context, target equipment.PPTarget, secret string) (pulse.ReadSession, pulse.ReadFault) {
	if slots := d.inventory.dialSlots; slots != nil {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			return nil, pulse.ReadLost
		}
	}
	return routerssh.OpenLiveWithRegistry(ctx, d.registry, target.Device, target.Credential.Metadata.User, secret)
}

func composeLiveReader(server *ipc.Server,
	inv liveInventory,
	vault equipment.Vault,
	ping *pulse.Collector,
	clock ...*inventory.Service) *pulse.ReadCollector {
	return composeLiveReaderWithRegistry(server.StartBackground, inv, vault, ping, nil, clock...)
}

func composeLiveReaderWithRegistry(start backgroundStart,
	inv liveInventory,
	vault equipment.Vault,
	ping *pulse.Collector,
	registry *routerssh.Registry,
	clock ...*inventory.Service) *pulse.ReadCollector {
	reachable := func(profile, id string, now time.Time) bool {
		snapshot, ok := ping.Snapshot(profile, now)
		return ok && snapshot.Devices[id].State == pulse.Online
	}
	dialer := liveDialer{inventory: inv, vault: vault, registry: registry, ping: ping}
	if len(clock) > 0 {
		dialer.clock = clock[0]
	}
	collector := pulse.NewReadCollector(inv, dialer, reachable, 4)
	collector.SetReporter(log.Printf)
	start(collector.Run)
	return collector
}
