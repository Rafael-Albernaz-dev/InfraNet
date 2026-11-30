package pulse

import (
	"context"
	"time"
)

type gatewayObservation struct {
	address           string
	checkedAt, downAt time.Time
	replied           bool
}

func (c *Collector) probeGateway(ctx context.Context, address string, scheduled time.Time) {
	if address == "" {
		c.mu.Lock()
		address = c.gateway.address
		c.mu.Unlock()
	}
	if address == "" {
		return
	}
	outcome := c.prober.Probe(ctx, address)
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if scheduled.Before(c.gateway.checkedAt) {
		return
	}
	if c.gateway.address != address {
		c.gateway = gatewayObservation{address: address}
	}
	c.gateway.checkedAt = scheduled
	switch outcome {
	case Reply:
		c.gateway.replied, c.gateway.downAt = true, time.Time{}
	case NoReply:
		if c.gateway.replied && c.gateway.downAt.IsZero() {
			c.gateway.downAt = scheduled
		}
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
