package presentation

import (
	"context"

	"infradesktop/internal/adapters/ipc"
)

func (a *App) finishCompanyMigration(ctx context.Context, fresh freshCollector) Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	current := accountResult(c.local.Call(ctx, ipc.Request{Op: "access.bootstrap"}))
	if a.client != c.local || !current.Authenticated || current.Profile != fresh.profile {
		return Result{Code: "PROFILE_CHANGED"}
	}
	pause := ipc.Request{Op: "collector.pause-local", Collector: &ipc.CollectorInput{SelectedOnly: true, Paused: true}}
	if reply := c.local.Call(ctx, pause); reply.Code != "OK" {
		return Result{Code: string(reply.Code)}
	}
	out := a.transferCompany(ctx, fresh)
	if out.Code != "OK" {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectorLoginTimeout)
		defer cancel()
		pause.Collector.Paused = false
		if reply := c.local.Call(cleanup, pause); reply.Code != "OK" {
			out.Code = "COLLECTOR_SOURCE_PAUSED"
		}
	}
	return out
}

func (a *App) transferCompany(ctx context.Context, fresh freshCollector) Result {
	if r := recoverCompanyMigration(ctx, fresh); r.Code != "OK" {
		r = ipc.ImportCollectorCompany(ctx, a.collector.local, fresh.client)
		if r.Code != "OK" {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectorLoginTimeout)
			defer cancel()
			if recovered := recoverCompanyMigration(cleanup, fresh); recovered.Code != "OK" {
				return Result{Code: string(r.Code)}
			}
		}
	}
	fresh.client.CloseCollectorRelay()
	view := accountResult(fresh.client.Call(ctx, ipc.Request{Op: "access.bootstrap"}))
	if view.Code != "OK" || !view.Authenticated || view.Profile != fresh.profile {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	return a.acceptFreshCollectorLocked(fresh, view)
}

func recoverCompanyMigration(ctx context.Context, fresh freshCollector) ipc.Response {
	fresh.client.CloseCollectorRelay()
	return fresh.client.Call(ctx, ipc.Request{Op: "collector.import-recover", Collector: &ipc.CollectorInput{ID: fresh.profile}})
}
