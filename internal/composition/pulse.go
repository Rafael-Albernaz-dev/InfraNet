package composition

import (
	"context"
	"log"
	"net/netip"
	"time"

	"infradesktop/internal/adapters/icmpprobe"
	"infradesktop/internal/adapters/netlocal"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type pulseInventory struct {
	access activeProfile
	store  equipment.Store
}

func (i pulseInventory) Targets(ctx context.Context) (string, []pulse.Target, bool) {
	profile, ok := i.access.ActiveProfile(ctx)
	if !ok {
		return "", nil, false
	}
	state, code := i.store.ReadEquipment(ctx, profile)
	if code != equipment.OK {
		return "", nil, false
	}
	targets := []pulse.Target{}
	for _, d := range state.Devices {
		// ignored: Only validation is needed; parsed address is not retained.
		if _, err := netip.ParseAddr(d.Address); equipment.CollectionActive(d) && err == nil && d.CPELogin == nil {
			var maintUntil time.Time
			if d.Maintenance != nil && d.Maintenance.Until != "" {
				// ignored: Invalid stored timestamp falls back to zero (not in maintenance).
				maintUntil, _ = time.Parse(time.RFC3339Nano, d.Maintenance.Until)
			}
			targets = append(targets, pulse.Target{ID: d.ID, Address: d.Address, Edge: d.Role == equipment.RoleEdge, MaintenanceUntil: maintUntil})
		}
	}
	return profile, targets, true
}
func composePulse(start backgroundStart, service activeProfile, store equipment.Store) *pulse.Collector {
	return composePulseWithProber(start, service, store, icmpprobe.Probe{})
}

func composePulseWithProber(start backgroundStart, service activeProfile, store equipment.Store, prober pulse.Prober) *pulse.Collector {
	collector := pulse.NewCollector(pulseInventory{service, store}, prober, 16)
	collector.SetReporter(log.Printf)
	collector.SetLocalNetwork(netlocal.New())
	if history, ok := store.(pulse.PresenceStore); ok {
		collector.SetPresenceStore(history)
	}
	start(collector.Run)
	return collector
}
