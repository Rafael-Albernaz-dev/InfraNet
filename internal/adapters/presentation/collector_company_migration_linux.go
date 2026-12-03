package presentation

import (
	"context"

	"infradesktop/internal/adapters/ipc"
)

func (a *App) finishCompanyMigration(ctx context.Context, fresh freshCollector) Result {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	c := a.collector
	current := accountResult(a.callOnClientLocked(ctx, c.local, ipc.Request{Op: "access.bootstrap"}))
	if a.client != c.local || !current.Authenticated || current.Profile != fresh.profile {
		return Result{Code: "PROFILE_CHANGED"}
	}
	pause := ipc.Request{Op: "collector.pause-local", Collector: &ipc.CollectorInput{SelectedOnly: true, Paused: true}}
	if reply := a.callOnClientLocked(ctx, c.local, pause); reply.Code != "OK" {
		return Result{Code: string(reply.Code)}
	}
	out := a.transferCompany(ctx, fresh)
	if out.Code != "OK" {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectorLoginTimeout)
		defer cancel()
		pause.Collector.Paused = false
		if reply := a.callOnClientLocked(cleanup, c.local, pause); reply.Code != "OK" {
			out.Code = "COLLECTOR_SOURCE_PAUSED"
		}
	}
	return out
}

func (a *App) transferCompany(ctx context.Context, fresh freshCollector) Result {
	local := a.collector.local
	r := withoutAppLock(a, func() ipcResponse { return importOrRecoverCompany(ctx, local, fresh) })
	if r.Code != "OK" {
		return Result{Code: string(r.Code)}
	}
	fresh.client.CloseCollectorRelay()
	view := accountResult(a.callOnClientLocked(ctx, fresh.client, ipc.Request{Op: "access.bootstrap"}))
	if view.Code != "OK" || !view.Authenticated || view.Profile != fresh.profile {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	return a.acceptFreshCollectorLocked(fresh, view)
}

// importOrRecoverCompany finishes a migration whose reply was lost before it
// imports again, and asks once more after a failed import. It runs without App.mu.
func importOrRecoverCompany(ctx context.Context, local *ipc.AccountClient, fresh freshCollector) ipc.Response {
	if recovered := recoverCompanyMigration(ctx, fresh); recovered.Code == "OK" {
		return recovered
	}
	r := ipc.ImportCollectorCompany(ctx, local, fresh.client)
	if r.Code == "OK" {
		return r
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectorLoginTimeout)
	defer cancel()
	if recovered := recoverCompanyMigration(cleanup, fresh); recovered.Code == "OK" {
		return recovered
	}
	return r
}

func recoverCompanyMigration(ctx context.Context, fresh freshCollector) ipc.Response {
	fresh.client.CloseCollectorRelay()
	return fresh.client.Call(ctx, ipc.Request{Op: "collector.import-recover", Collector: &ipc.CollectorInput{ID: fresh.profile}})
}
