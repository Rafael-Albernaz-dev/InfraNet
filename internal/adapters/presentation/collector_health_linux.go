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
	ctx, cancel := context.WithTimeout(context.Background(), ipc.Budget)
	defer cancel()
	if !a.mu.LockContext(ctx) {
		return CollectorReadHealthView{Code: string(foundation.Deadline)}
	}
	c := a.collector
	if c == nil || c.remote == nil || !c.config.OnServer {
		a.mu.Unlock()
		return CollectorReadHealthView{Code: string(foundation.Unavailable)}
	}
	lane := c.collectorHealth(a.ctx)
	query := c.remote.CollectorHealthQuery()
	a.mu.Unlock()
	stop := context.AfterFunc(lane.ctx, cancel)
	defer stop()
	r := lane.readHealth(ctx, query)
	if r.Code != foundation.OK || r.Data == nil || r.Data.Collector == nil || r.Data.Collector.Health == nil {
		code := string(r.Code)
		if code == "" || code == "OK" {
			code = string(foundation.Unavailable)
		}
		return CollectorReadHealthView{Code: code}
	}
	return CollectorReadHealthView{Code: "OK", Health: r.Data.Collector.Health}
}

func (a *App) CollectorContact() bool {
	c := a.collector
	if c == nil {
		return false
	}
	lane := c.contact.Load()
	if lane == nil {
		return false
	}
	r := lane.read(lane.ctx, ipc.CollectorHealthQuery{})
	return c.contact.Load() == lane && r.Code == foundation.OK && r.Data != nil && r.Data.Collector != nil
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
	if a.switchingCompany || c.detached != nil {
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
	generation := a.ppGeneration
	ctx, cancel := context.WithCancel(lane.ctx)
	stop := context.AfterFunc(a.bindingContextLocked(), cancel)
	defer stop()
	defer cancel()
	a.mu.Unlock()
	r := lane.read(ctx, query)

	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.ppGeneration || c.health != lane || c.remote != lane.remote || query != c.remote.CollectorHealthQuery() {
		return CollectorStatusView{Code: string(foundation.ProfileChanged), CollectionAge: -1}
	}
	out := c.statusView()
	c.applyCollectorHealth(&out, r)
	return out
}

func (c *collectorDesktop) collectorHealth(ctx context.Context) *collectorHealthLane {
	if c.health == nil || c.health.remote != c.remote {
		c.closeCollectorHealthView()
		c.health = newCollectorHealthLane(ctx, c.remote)
	}
	return c.health
}

// Caller owns the app lock. Contact only checks the live transport on this pinned endpoint.
func (c *collectorDesktop) trackCollectorContact(ctx context.Context) {
	if !c.config.OnServer || c.remote == nil || c.detached != nil || c.contact.Load() != nil {
		return
	}
	c.contact.Store(newCollectorHealthLane(ctx, c.remote))
}

func newCollectorHealthLane(ctx context.Context, remote *ipc.AccountClient) *collectorHealthLane {
	lifetime, cancel := context.WithCancel(ctx)
	return &collectorHealthLane{
		ctx: lifetime, cancel: cancel, remote: remote,
		read:       remote.CollectorHealthReader(lifetime),
		readHealth: remote.CollectorReadHealthReader(lifetime),
	}
}

func (c *collectorDesktop) closeCollectorHealth() {
	if lane := c.contact.Swap(nil); lane != nil {
		lane.cancel()
	}
	c.closeCollectorHealthView()
}

func (c *collectorDesktop) closeCollectorHealthView() {
	if c.health != nil {
		c.health.cancel()
		c.health = nil
	}
	c.lastReply, c.version = time.Time{}, ""
}
