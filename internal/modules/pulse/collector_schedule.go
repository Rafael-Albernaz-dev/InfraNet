package pulse

import (
	"context"
	"sync"
	"time"
)

type probeCadence struct {
	interval time.Duration
	next     time.Time
	last     time.Time
	busy     bool
}

type scheduledProbe struct {
	target  Target
	cadence *probeCadence
	due     time.Time
}

// syncProbeCadence runs under Collector.mu. Changing a policy keeps the
// previous probe time, while removing a device or changing its address resets it.
func (c *Collector) syncProbeCadence(targets []Target) {
	next := make(map[string]*probeCadence, len(targets))
	for _, target := range targets {
		var state *probeCadence
		if before, ok := c.sampleTargets[target.ID]; ok && before.Address == target.Address {
			state = c.probeCadence[target.ID]
		}
		if state == nil {
			state = &probeCadence{}
		}
		next[target.ID] = state
	}
	c.probeCadence = next
}

// dueProbes runs under Collector.mu.
func (c *Collector) dueProbes(tick int, at time.Time) []scheduledProbe {
	var due []scheduledProbe
	for _, target := range c.targets {
		state := c.probeCadence[target.ID]
		interval := target.Policy.PingInterval()
		if state.interval != interval {
			state.interval = interval
			state.next = rephaseDue(target.ID, interval, interval, tick, at, state.last)
		}
		if !state.busy && tickDue(at, state.next) {
			due = append(due, scheduledProbe{target, state, state.next})
			state.last, state.next, state.busy = at, at.Add(interval), true
		}
	}
	return due
}

func (c *Collector) probeDevices(ctx context.Context, tracker *Tracker, pending []scheduledProbe, now func() time.Time) {
	var workers sync.WaitGroup
	defer workers.Wait()
	for i, probe := range pending {
		select {
		case c.slots <- struct{}{}:
			if ctx.Err() == nil {
				workers.Go(func() { c.probeDevice(ctx, tracker, probe, now) })
				continue
			}
			<-c.slots
		case <-ctx.Done():
		}
		c.mu.Lock()
		for _, waiting := range pending[i:] {
			waiting.cadence.busy = false
		}
		c.mu.Unlock()
		return
	}
}

func (c *Collector) probeDevice(ctx context.Context, tracker *Tracker, probe scheduledProbe, now func() time.Time) {
	defer func() { <-c.slots }()
	defer func() {
		c.mu.Lock()
		probe.cadence.busy = false
		c.mu.Unlock()
	}()
	// The adapter's ICMP wait is two seconds. Bound the full call as well.
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	sample := c.probe(probeCtx, probe.target.Address)
	if ctx.Err() == nil {
		sample.At = now()
		c.recordSample(tracker, probe.target, sample, probe.due)
	}
}
