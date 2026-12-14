package composition

import (
	"context"
	"log"
	"net/netip"
	"sync"
	"time"

	"infradesktop/internal/adapters/icmpprobe"
	"infradesktop/internal/adapters/netlocal"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type equipmentModSeqStore interface {
	EquipmentModSeq(string) uint64
}

type pulseInventory struct {
	access activeProfile
	store  equipment.Store
}

func (i pulseInventory) Targets(ctx context.Context) (string, []pulse.Target, bool) {
	profile, ok := i.access.ActiveProfile(ctx)
	if !ok {
		return "", nil, false
	}
	return i.reloadTargets(ctx, profile)
}

func (i pulseInventory) reloadTargets(ctx context.Context, profile string) (string, []pulse.Target, bool) {
	state, code := i.store.ReadEquipment(ctx, profile)
	if code != equipment.OK {
		return "", nil, false
	}
	targets := make([]pulse.Target, 0, len(state.Devices))
	for _, d := range state.Devices {
		// ignored: Only validation is needed; parsed address is not retained.
		if _, err := netip.ParseAddr(d.Address); equipment.CollectionActive(d) && err == nil && d.CPELogin == nil {
			var maintUntil time.Time
			if d.Maintenance != nil && d.Maintenance.Until != "" {
				// ignored: Invalid stored timestamp falls back to zero (not in maintenance).
				maintUntil, _ = time.Parse(time.RFC3339Nano, d.Maintenance.Until)
			}
			policy := state.ResolvePulsePolicy(d.ID, d.GroupID).Effective
			targets = append(targets, pulse.Target{
				ID: d.ID, Address: d.Address, Edge: d.Role == equipment.RoleEdge, MaintenanceUntil: maintUntil, Policy: policy,
			})
		}
	}
	return profile, targets, true
}

type cachedPulseInventory struct {
	base        pulseInventory
	mu          sync.Mutex
	cachedProf  string
	cachedSeq   uint64
	cachedReady bool
	cachedList  []pulse.Target
}

func (c *cachedPulseInventory) Targets(ctx context.Context) (string, []pulse.Target, bool) {
	profile, ok := c.base.access.ActiveProfile(ctx)
	if !ok {
		return "", nil, false
	}
	seqStore, hasSeq := c.base.store.(equipmentModSeqStore)
	if !hasSeq {
		return c.base.reloadTargets(ctx, profile)
	}
	seq := seqStore.EquipmentModSeq(profile)
	c.mu.Lock()
	if c.cachedReady && c.cachedProf == profile && c.cachedSeq == seq {
		cached := c.cachedList
		c.mu.Unlock()
		return profile, cached, true
	}
	c.mu.Unlock()
	prof, targets, ok := c.base.reloadTargets(ctx, profile)
	if ok {
		c.mu.Lock()
		c.cachedProf, c.cachedSeq, c.cachedReady, c.cachedList = prof, seq, true, targets
		c.mu.Unlock()
	}
	return prof, targets, ok
}

func composePulse(start backgroundStart, service activeProfile, store equipment.Store) *pulse.Collector {
	return composePulseWithProber(start, service, store, icmpprobe.Probe{})
}

func composePulseWithProber(start backgroundStart, service activeProfile, store equipment.Store, prober pulse.Prober) *pulse.Collector {
	collector := pulse.NewCollector(&cachedPulseInventory{base: pulseInventory{service, store}}, prober, 16)
	collector.SetReporter(log.Printf)
	collector.SetLocalNetwork(netlocal.New())
	if history, ok := store.(pulse.PresenceStore); ok {
		collector.SetPresenceStore(history)
	}
	start(collector.Run)
	return collector
}
