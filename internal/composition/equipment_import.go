package composition

import (
	"context"
	"log"
	"time"

	"infradesktop/internal/adapters/importfile"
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

type activeProfile interface {
	ActiveProfile(context.Context) (string, bool)
}

type backgroundStart func(func(context.Context))

type equipmentHost struct {
	start    backgroundStart
	registry *routerssh.Registry
	limits   collectionLimits
}

func composeEquipment(
	service *access.Service, store *storage.Store, provider vault.Provider,
	collector *pulse.Collector, reader *pulse.ReadCollector, host ...equipmentHost,
) *equipment.Service {
	var h equipmentHost
	if len(host) > 0 {
		h = host[0]
	}
	inv := newInventory(service, store, provider, h.registry)
	inv.Pulse = collector
	rad := radio.New(inv)
	if h.start != nil {
		if reader == nil {
			reader = startEquipmentRounds(h, liveInventory{access: service, store: store}, vault.New(provider), collector, inv, rad)
		} else {
			startRadioRounds(h.start, service, inv, rad, collector, nil)
		}
	}
	inv.Live = reader
	return composeEquipmentHandler(service, store, inv, rad)
}

func newInventory(service *access.Service, store *storage.Store, provider vault.Provider, registry *routerssh.Registry) *inventory.Service {
	inv := inventory.New(service, store, vault.New(provider), routerssh.Adapter{Registry: registry}, equipmentIDs{}, time.Now)
	inv.Parser, inv.Digester = importfile.Parser{}, importfile.Parser{}
	return inv
}

func composeEquipmentHandler(service *access.Service, store *storage.Store,
	inv *inventory.Service, rad *radio.Service,
) *equipment.Service {
	mon := monitoring.New(service, store)
	ppp := pppoe.New(inv, mon)
	ppp.APRegistration = rad.EnsureAPRegistration
	return &equipment.Service{Handler: radio.NewComposite(inv, ppp, rad, mon)}
}

func startEquipmentRounds(host equipmentHost, live liveInventory, secrets equipment.Vault,
	ping *pulse.Collector, inv *inventory.Service, rad *radio.Service,
) *pulse.ReadCollector {
	live.follow, live.dialSlots = rad.FollowEnlaceSessions, host.limits.dial
	reader := composeLiveReaderWithRegistry(host.start, live, secrets, ping, host.registry, inv)
	reader.SetAPRegistrationSlots(host.limits.registration)
	startRadioRounds(host.start, live.access, inv, rad, ping, host.limits.contact)
	return reader
}

func startRadioRounds(start backgroundStart, profile activeProfile, inv *inventory.Service,
	rad *radio.Service, ping *pulse.Collector, slots chan struct{},
) {
	composeFirstContacts(start, profile, inv, ping, slots)
	start(func(ctx context.Context) {
		rad.RunEnlace(ctx, func() (string, bool) { return profile.ActiveProfile(ctx) })
	})
	start(func(ctx context.Context) {
		rad.RunAPRegistration(ctx, func() (string, bool) { return profile.ActiveProfile(ctx) }, logScheduledAPRegistration)
	})
}

func logScheduledAPRegistration(device string, duration time.Duration, code equipment.Code) {
	log.Printf("radio event=scheduled_registration device=%s duration_ms=%d code=%s", device, duration.Milliseconds(), code)
}
