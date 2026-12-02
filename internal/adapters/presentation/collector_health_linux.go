package presentation

import (
	"context"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/pulse"
)

type CollectorReadHealthView struct {
	Code   string                 `json:"code"`
	Health *pulse.CollectorHealth `json:"health,omitempty"`
}

type collectorHealthLane struct {
	ctx        context.Context
	cancel     context.CancelFunc
	remote     *ipc.AccountClient
	read       func(context.Context, ipc.CollectorHealthQuery) ipc.Response
	readHealth func(context.Context, ipc.CollectorHealthQuery) ipc.Response
}

func (a *App) CollectorHealth() CollectorReadHealthView {
	a.mu.Lock()
	c := a.collector
	if c == nil || c.remote == nil || !c.config.OnServer {
		a.mu.Unlock()
		return CollectorReadHealthView{Code: string(foundation.Unavailable)}
	}
	lane := c.collectorHealth(a.ctx)
	query := c.remote.CollectorHealthQuery()
	a.mu.Unlock()
	r := lane.readHealth(lane.ctx, query)
	if r.Code != foundation.OK || r.Data == nil || r.Data.Collector == nil || r.Data.Collector.Health == nil {
		code := string(r.Code)
		if code == "" || code == "OK" {
			code = string(foundation.Unavailable)
		}
		return CollectorReadHealthView{Code: code}
	}
	return CollectorReadHealthView{Code: "OK", Health: r.Data.Collector.Health}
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
			ctx: lifetime, cancel: cancel, remote: c.remote,
			read:       c.remote.CollectorHealthReader(lifetime),
			readHealth: c.remote.CollectorReadHealthReader(lifetime),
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
