package presentation

import "context"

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
