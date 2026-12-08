package presentation

import (
	"context"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/foundation"
)

type NetworkServiceView struct {
	Code   string                `json:"code"`
	Status *atlassync.LinkStatus `json:"status,omitempty"`
}

func (a *App) NetworkServiceStatus() NetworkServiceView {
	return a.networkServiceExchange("atlas.status", ipc.AtlasInput{})
}

func (a *App) NetworkServiceLink(endpoint, invite string) NetworkServiceView {
	return a.networkServiceExchange("atlas.link", ipc.AtlasInput{Endpoint: endpoint, Invite: invite})
}

func (a *App) NetworkServiceUnlink() NetworkServiceView {
	return a.networkServiceExchange("atlas.unlink", ipc.AtlasInput{})
}

func (a *App) networkServiceExchange(op string, in ipc.AtlasInput) NetworkServiceView {
	ctx, cancel := context.WithTimeout(context.Background(), ipc.RequestBudget(op))
	defer cancel()
	if !a.mu.LockContext(ctx) {
		return NetworkServiceView{Code: string(foundation.Deadline)}
	}
	c := a.collector
	if c == nil || c.remote == nil || !c.config.OnServer {
		a.mu.Unlock()
		return NetworkServiceView{Code: string(foundation.Unavailable)}
	}
	remote := c.remote
	query := remote.CollectorHealthQuery()
	lane := c.collectorHealth(a.ctx)
	a.mu.Unlock()
	stop := context.AfterFunc(lane.ctx, cancel)
	defer stop()
	r := remote.AtlasExchange(ctx, query, op, in)
	if r.Code != foundation.OK || r.Data == nil || r.Data.Atlas == nil {
		code := string(r.Code)
		if code == "" || code == "OK" {
			code = string(foundation.Unavailable)
		}
		return NetworkServiceView{Code: code}
	}
	st := r.Data.Atlas.Status
	return NetworkServiceView{Code: "OK", Status: &st}
}
