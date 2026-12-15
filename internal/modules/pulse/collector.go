package pulse

import (
	"context"
	"sync"
	"time"

	"infradesktop/internal/modules/equipment"
)

const Slots = equipment.PulsePingMin

func Slot(id string) int { return slotHash(id, Slots) }

func slotHash(id string, slots int) int {
	// FNV-1a keeps scheduling stable across daemon restarts without runtime state.
	var hash uint32 = 2166136261
	for i := 0; i < len(id); i++ {
		hash = (hash ^ uint32(id[i])) * 16777619
	}
	return int(hash % uint32(slots))
}

type Collector struct {
	report        func(string, ...any)
	mu            sync.Mutex
	publish       sync.Mutex
	inventory     Inventory
	prober        Prober
	localNet      LocalNetwork
	slots         chan struct{}
	profile       string
	targets       []Target
	tracker       *Tracker
	presence      PresenceStore
	samples       map[string][]Sample
	sampleTargets map[string]Target
	probeCadence  map[string]*probeCadence
	gateway       gatewayObservation
	loggedNetwork Network
	loggedBursts  map[time.Time]int
	loggedLinks   connectivityStatus
}

func NewCollector(inv Inventory, prober Prober, limit int) *Collector {
	return &Collector{inventory: inv, prober: prober, slots: make(chan struct{}, max(1, min(16, limit))), tracker: NewTracker()}
}
func (c *Collector) SetPresenceStore(store PresenceStore) { c.presence = store }
func (c *Collector) SetLocalNetwork(local LocalNetwork) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.localNet = local
}
func (c *Collector) refresh(ctx context.Context) {
	profile, targets, ok := c.inventory.Targets(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !ok {
		profile, targets = "", nil
	}
	profileChanged := profile != c.profile
	if profileChanged || len(targets) == 0 && len(c.targets) > 0 {
		c.gateway = gatewayObservation{}
		c.tracker = NewTracker()
		c.probeCadence = nil
		c.loggedNetwork = ""
		c.loggedBursts = nil
		c.loggedLinks = connectivityStatus{}
	}
	c.syncProbeCadence(targets)
	c.syncSamples(targets, profile)
	c.profile, c.targets = profile, targets
	c.tracker.Sync(targets)
	if profileChanged && c.presence != nil && profile != "" {
		values, err := c.presence.LoadPresence(ctx, profile)
		if err == nil {
			c.tracker.Restore(values)
		}
	}
}
func (c *Collector) Step(ctx context.Context, second int, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	if second == 0 {
		c.refresh(ctx)
	}
	c.probeSlot(ctx, second, now, func() time.Time { return now })
}
func (c *Collector) probeSlot(ctx context.Context, tick int, scheduled time.Time, now func() time.Time) {
	c.mu.Lock()
	if len(c.targets) == 0 {
		c.mu.Unlock()
		return
	}
	pending := c.dueProbes(tick, scheduled)
	gatewayDue := c.gateway.due(scheduled)
	tracker, local := c.tracker, c.localNet
	c.mu.Unlock()
	var gateway sync.WaitGroup
	if local != nil {
		tracker.setLocalOnline(local.Online(), scheduled)
		if gatewayDue {
			gateway.Go(func() { c.probeGateway(ctx, tracker, local.Gateway(), scheduled) })
		}
	}
	c.probeDevices(ctx, tracker, pending, now)
	gateway.Wait()
	c.publishSlotSnapshot(ctx, tracker, now())
}
func (c *Collector) publishSlotSnapshot(ctx context.Context, tracker *Tracker, snapAt time.Time) {
	c.publish.Lock()
	defer c.publish.Unlock()
	c.mu.Lock()
	profile := c.profile
	current := c.tracker == tracker
	snap := c.networkSnapshot(tracker, snapAt)
	c.mu.Unlock()
	if !current || profile == "" {
		return
	}
	c.logSnapshotTransitions(tracker, snap)
	if c.presence != nil {
		if err := c.presence.SavePresence(ctx, profile, snap, snapAt); err != nil {
			return // The next probe retries; the durable checkpoint is not advanced on failure.
		}
	}
}
func (c *Collector) Snapshot(profile string, now time.Time) (Snapshot, bool) {
	c.mu.Lock()
	if profile == "" || profile != c.profile {
		c.mu.Unlock()
		return Snapshot{}, false
	}
	snap := c.networkSnapshot(c.tracker, now)
	for id, status := range snap.Devices {
		target := c.sampleTargets[id]
		if !stale(status.CheckedAt, now, target.Policy.PresenceFreshness()) {
			status.LatencyLoss = latencyLossWithin(c.samples[id], now, sampleWindow(target))
		}
		snap.Devices[id] = status
	}
	c.mu.Unlock()
	return snap, true
}
func (c *Collector) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	c.runTicks(ctx, ticker.C)
}
func (c *Collector) runTicks(ctx context.Context, ticks <-chan time.Time) {
	var workers sync.WaitGroup
	defer workers.Wait()
	done := make(chan int, Slots)
	busy := [Slots]bool{}
	launch := func(tick int, scheduled time.Time) {
		second := tick % Slots
		if second == 0 {
			c.refresh(ctx)
		}
		if busy[second] || ctx.Err() != nil {
			return
		}
		busy[second] = true
		workers.Add(1)
		go func() {
			defer workers.Done()
			c.probeSlot(ctx, tick, scheduled, time.Now)
			done <- second
		}()
	}
	second := 0
	launch(second, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case slot := <-done:
			busy[slot] = false
		case tick := <-ticks:
			second++
			// At most one pending slice per slot: saturation never creates an unbounded queue.
			launch(second, tick)
		}
	}
}
