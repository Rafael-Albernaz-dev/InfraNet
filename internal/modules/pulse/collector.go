package pulse

import (
	"context"
	"sync"
	"time"
)

const Slots = 10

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
	edgeIfaces    map[string]string
	loggedNetwork Network
	loggedBursts  map[time.Time]int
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
	if profile != c.profile {
		c.tracker = NewTracker()
		c.loggedNetwork = ""
		c.loggedBursts = nil
		c.edgeIfaces = nil
	}
	c.syncEdgeIfaces(targets, profile)
	c.syncSamples(targets, profile)
	c.profile, c.targets = profile, targets
	c.tracker.Sync(targets)
	if c.presence != nil && profile != "" {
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
func (c *Collector) probeSlot(ctx context.Context, second int, scheduled time.Time, now func() time.Time) {
	c.mu.Lock()
	targets := append([]Target(nil), c.targets...)
	tracker := c.tracker
	c.mu.Unlock()
	var wg sync.WaitGroup
	for _, target := range targets {
		if Slot(target.ID) != second {
			continue
		}
		select {
		case c.slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		if ctx.Err() != nil {
			<-c.slots
			break
		}
		wg.Add(1)
		go func(target Target) {
			defer wg.Done()
			defer func() { <-c.slots }()
			sample := c.probe(ctx, target.Address)
			if ctx.Err() == nil {
				sample.At = now()
				iface := ""
				if target.Edge && sample.Outcome == Reply {
					iface = c.routeInterface(target.Address)
				}
				c.recordSample(tracker, target, sample, iface, scheduled)
			}
		}(target)
	}
	wg.Wait()
	c.publishSlotSnapshot(ctx, tracker, now())
}
func (c *Collector) publishSlotSnapshot(ctx context.Context, tracker *Tracker, snapAt time.Time) {
	c.mu.Lock()
	profile := c.profile
	current := c.tracker == tracker
	local := c.localNet
	targets := append([]Target(nil), c.targets...)
	edgeIfaces := cloneEdgeIfaces(c.edgeIfaces)
	c.mu.Unlock()
	if !current || profile == "" {
		return
	}
	snap := tracker.Snapshot(snapAt)
	applyNetworkReason(&snap, local, targets, edgeIfaces)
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
	snap := c.tracker.Snapshot(now)
	for id, status := range snap.Devices {
		if !stale(status.CheckedAt, now) {
			status.LatencyLoss = LatencyLoss(c.samples[id], now)
		}
		snap.Devices[id] = status
	}
	local := c.localNet
	targets := append([]Target(nil), c.targets...)
	edgeIfaces := cloneEdgeIfaces(c.edgeIfaces)
	c.mu.Unlock()
	applyNetworkReason(&snap, local, targets, edgeIfaces)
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
	launch := func(second int, scheduled time.Time) {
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
			c.probeSlot(ctx, second, scheduled, time.Now)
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
			second = (second + 1) % Slots
			// At most one pending slice per slot: saturation never creates an unbounded queue.
			launch(second, tick)
		}
	}
}
