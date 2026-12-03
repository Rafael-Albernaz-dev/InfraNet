package presentation

import (
	"context"
	"log"
	"os"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

func (a *App) invalidateBindingsLocked() {
	if a.cancelBindings != nil {
		a.cancelBindings()
		a.bindingCtx, a.cancelBindings = nil, nil
	}
	a.ppGeneration++
}

func (a *App) beginCompanyTransitionLocked() func() {
	a.invalidateBindingsLocked()
	a.switchingCompany = true
	a.terminals.closeAll()
	return func() { a.switchingCompany = false }
}

func (a *App) bindingContextLocked() context.Context {
	if a.bindingCtx == nil {
		a.bindingCtx, a.cancelBindings = context.WithCancel(a.ctx)
	}
	return a.bindingCtx
}

func (a *App) callClientLocked(q ipcRequest) ipcResponse {
	if a.switchingCompany && q.ExpectedProfile != "" {
		return ipcResponse{Code: "PROFILE_CHANGED"}
	}
	ctx := a.bindingContextLocked()
	return a.callOnClientLocked(ctx, a.client, q)
}

// callBinding budgets both lock admission and the exchange. It owns no state
// on return, so there is no unbounded reacquisition after the transport call.
func (a *App) callBinding(ctx context.Context, q ipcRequest) ipcResponse {
	if trace := tracePPPOpen(q.Op); trace != nil {
		defer trace()
	}
	if !a.mu.LockContext(ctx) {
		return ipcResponse{Code: foundation.Deadline}
	}
	if a.switchingCompany && q.ExpectedProfile != "" {
		a.mu.Unlock()
		return ipcResponse{Code: foundation.ProfileChanged}
	}
	scope, client := a.bindingContextLocked(), a.client
	a.mu.Unlock()
	request, cancel := context.WithCancel(ctx)
	unsubscribe := context.AfterFunc(scope, cancel)
	defer unsubscribe()
	defer cancel()
	r := client.Call(request, q)
	if scope.Err() != nil {
		return ipcResponse{Code: foundation.ProfileChanged}
	}
	if ctx.Err() != nil && r.Code != ipc.CollectorUnavailable && r.Code != ipc.CollectorRelayLimit {
		return ipcResponse{Code: foundation.Deadline}
	}
	return r
}

func tracePPPOpen(op string) func() {
	switch op {
	case "inventory.get", "pppoe.current", "pppoe.session-get":
	default:
		return nil
	}
	started := time.Now()
	deadline, err := time.Parse(time.RFC3339Nano, os.Getenv("INFRANET_TRACE_PPP_OPEN_UNTIL"))
	if err != nil || !started.Before(deadline) || deadline.Sub(started) > 10*time.Minute {
		return nil
	}
	return func() {
		if end := time.Now(); !end.After(deadline) {
			log.Printf("ppp_open op=%s start=%s end=%s", op, started.Format(time.RFC3339Nano), end.Format(time.RFC3339Nano))
		}
	}
}

// The caller owns App.mu for its local state before and after the exchange.
// A company transition cancels the captured context and discards late replies.
func (a *App) callOnClientLocked(ctx context.Context, client ipcClient, q ipcRequest) ipcResponse {
	generation := a.ppGeneration
	r := withoutAppLock(a, func() ipcResponse { return client.Call(ctx, q) })
	if generation != a.ppGeneration {
		return ipcResponse{Code: "PROFILE_CHANGED"}
	}
	return r
}

func withoutAppLock[T any](a *App, work func() T) T {
	a.mu.Unlock()
	defer a.mu.Lock()
	return work()
}
