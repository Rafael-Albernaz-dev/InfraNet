package composition

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/pulse"
	"sync"
	"time"
)

func composeFirstContacts(start backgroundStart, auth activeProfile, inv *inventory.Service, ping *pulse.Collector, slots chan struct{}) {
	if slots == nil {
		slots = make(chan struct{}, 2)
	}
	start(func(ctx context.Context) {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		var cache firstContactCache
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				cache.runRound(ctx, auth, inv, ping, now, slots)
			}
		}
	})
}

type firstContactCache struct {
	profile   string
	seq       uint64
	ready     bool
	hasNext   bool
	nextCheck time.Time
}

func (cache *firstContactCache) runRound(ctx context.Context, auth activeProfile, inv *inventory.Service,
	ping *pulse.Collector, now time.Time, slots chan struct{},
) {
	profile, ok := auth.ActiveProfile(ctx)
	if !ok {
		return
	}
	seqStore, hasSeq := inv.Store.(equipmentModSeqStore)
	var seq uint64
	if hasSeq {
		seq = seqStore.EquipmentModSeq(profile)
		if cache.ready && cache.profile == profile && cache.seq == seq && (!cache.hasNext || now.Before(cache.nextCheck)) {
			return
		}
	}
	anyDue, nextDue := firstContactRound(ctx, auth, inv, ping, now, slots)
	if hasSeq && !anyDue {
		cache.profile, cache.seq, cache.ready = profile, seq, true
		cache.hasNext, cache.nextCheck = !nextDue.IsZero(), nextDue
	} else {
		cache.ready = false
	}
}

func firstContactRound(ctx context.Context, auth activeProfile, inv *inventory.Service,
	ping *pulse.Collector, now time.Time, slots chan struct{},
) (bool, time.Time) {
	profile, ok := auth.ActiveProfile(ctx)
	if !ok {
		return false, time.Time{}
	}
	snapshot, ok := ping.Snapshot(profile, now)
	if !ok {
		return true, time.Time{}
	}
	state, code := inv.Store.ReadEquipment(ctx, profile)
	if code != equipment.OK {
		return true, time.Time{}
	}
	revisions := map[string]uint64{}
	for _, cr := range state.Credentials {
		revisions[cr.Metadata.ID] = cr.Metadata.Revision
	}
	anyDue := false
	var nextDue time.Time
	var workers sync.WaitGroup
	runner := firstContactRunner{ctx: ctx, auth: auth, inv: inv, ping: ping, slots: slots, workers: &workers}
	for _, d := range state.Devices {
		revision := revisions[d.CredentialID]
		if d.CPELogin != nil || revision == 0 {
			continue
		}
		if !inv.AutomaticContactDue(profile, d, revision, now) {
			nextDue = earlierTime(nextDue, inv, profile, d, revision, now)
			continue
		}
		anyDue = true
		if snapshot.Devices[d.ID].State != pulse.Online {
			continue
		}
		if !runner.launch(profile, d) {
			workers.Wait()
			return anyDue, nextDue
		}
	}
	workers.Wait()
	return anyDue, nextDue
}

func earlierTime(
	best time.Time, inv *inventory.Service, profile string, d equipment.Device, revision uint64, now time.Time,
) time.Time {
	at, ok := inv.NextAutomaticContactAt(profile, d, revision, now)
	if !ok || (!best.IsZero() && !at.Before(best)) {
		return best
	}
	return at
}

type firstContactRunner struct {
	ctx     context.Context
	auth    activeProfile
	inv     *inventory.Service
	ping    *pulse.Collector
	slots   chan struct{}
	workers *sync.WaitGroup
}

func (r firstContactRunner) launch(profile string, d equipment.Device) bool {
	select {
	case r.slots <- struct{}{}:
	case <-r.ctx.Done():
		return false
	}
	r.workers.Add(1)
	go func() {
		defer r.workers.Done()
		defer func() { <-r.slots }()
		active := func() bool {
			current, ok := r.auth.ActiveProfile(r.ctx)
			if !ok || current != profile {
				return false
			}
			snapshot, ok := r.ping.Snapshot(profile, time.Now())
			return ok && snapshot.Devices[d.ID].State == pulse.Online
		}
		// ignored: the durable attempt contains the network outcome; a changed company abandons this round.
		_ = r.inv.AutomaticContact(r.ctx, profile, d, active)
	}()
	return true
}
