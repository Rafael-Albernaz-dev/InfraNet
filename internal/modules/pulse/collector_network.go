package pulse

import (
	"context"
	"time"
)

const gatewayInterval = 30 * time.Second

type gatewayObservation struct {
	failures          int
	address           string
	checkedAt, downAt time.Time
	replied           bool
}

func (c *Collector) probeGateway(ctx context.Context, tracker *Tracker, address string, scheduled time.Time) {
	address = c.reserveGateway(tracker, address, scheduled)
	if address == "" {
		return
	}
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-ctx.Done():
		return
	}
	outcome := c.prober.Probe(ctx, address)
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if tracker != c.tracker || !scheduled.Equal(c.gateway.checkedAt) {
		return
	}
	switch outcome {
	case Reply:
		c.gateway.replied, c.gateway.downAt, c.gateway.failures = true, time.Time{}, 0
	case NoReply:
		if c.gateway.replied && c.gateway.downAt.IsZero() {
			c.gateway.failures++
			if c.gateway.failures == 3 {
				c.gateway.downAt = scheduled
			}
		}
	default:
		c.gateway.failures = 0
	}
}

func (c *Collector) networkSnapshot(tracker *Tracker, now time.Time) Snapshot {
	snap := tracker.Snapshot(now)
	snap.GatewayDownSince = c.gateway.downAt
	if snap.Network == NoResponse && !snap.GatewayDownSince.IsZero() {
		snap.Reason = ReasonGatewaySilent
	}
	return snap
}

func (c *Collector) reserveGateway(tracker *Tracker, address string, scheduled time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tracker != tracker || !c.gateway.due(scheduled) {
		return ""
	}
	if address == "" {
		address = c.gateway.address
	}
	if address != c.gateway.address {
		c.gateway = gatewayObservation{address: address}
	}
	c.gateway.checkedAt = scheduled
	return address
}

func (g gatewayObservation) due(scheduled time.Time) bool {
	return g.checkedAt.IsZero() || tickDue(scheduled, g.checkedAt.Add(gatewayInterval))
}
