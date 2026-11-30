package presentation

import (
	"context"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

type collectorHealthLane struct {
	ctx    context.Context
	cancel context.CancelFunc
	remote *ipc.AccountClient
	read   func(context.Context, ipc.CollectorHealthQuery) ipc.Response
}

func (a *App) CollectorStatus() CollectorStatusView {
	a.mu.Lock()
	if a.collector == nil {
		a.mu.Unlock()
		return CollectorStatusView{Code: string(foundation.Unavailable)}
	}
	return a.readCollectorHealthLocked()
}

// readCollectorHealthLocked captures the selected session under the app lock,
// then releases it before waiting on the independent relay.
func (a *App) readCollectorHealthLocked() CollectorStatusView {
	c := a.collector
	if c.detached != nil {
		a.mu.Unlock()
		return CollectorStatusView{Code: "OK", CollectionAge: -1}
	}
	if c.remote == nil {
		out := c.statusView()
		a.mu.Unlock()
		return out
	}
	lane := c.collectorHealth(a.ctx)
	query := c.remote.CollectorHealthQuery()
	a.mu.Unlock()
	r := lane.read(lane.ctx, query)

	a.mu.Lock()
	defer a.mu.Unlock()
	if c.health != lane || c.remote != lane.remote || query != c.remote.CollectorHealthQuery() {
		return CollectorStatusView{Code: string(foundation.ProfileChanged), CollectionAge: -1}
	}
	out := c.statusView()
	c.applyCollectorHealth(&out, r)
	return out
}

func (c *collectorDesktop) collectorHealth(ctx context.Context) *collectorHealthLane {
	if c.health == nil || c.health.remote != c.remote {
		c.closeCollectorHealth()
		lifetime, cancel := context.WithCancel(ctx)
		c.health = &collectorHealthLane{
			ctx: lifetime, cancel: cancel, remote: c.remote, read: c.remote.CollectorHealthReader(lifetime),
		}
	}
	return c.health
}

func (c *collectorDesktop) closeCollectorHealth() {
	if c.health != nil {
		c.health.cancel()
		c.health = nil
	}
	c.lastReply, c.version = time.Time{}, ""
}
