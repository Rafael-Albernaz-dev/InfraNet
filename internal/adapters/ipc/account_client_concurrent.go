package ipc

import (
	"context"

	"infradesktop/internal/modules/foundation"
)

type accountCallState struct {
	query  CollectorHealthQuery
	ctx    context.Context
	cancel context.CancelFunc
}

func (c *AccountClient) accountState() *accountCallState {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	return c.active
}

// The ordered flow alone edits the durable grant and unpublished auth state.
func (c *AccountClient) publishAccountState() {
	c.stateMu.Lock()
	defer c.stateMu.Unlock()
	query := CollectorHealthQuery{c.session, c.profile, c.activation}
	if c.active != nil {
		if c.active.ctx.Err() == nil && c.active.query == query {
			return
		}
		c.active.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.active = &accountCallState{query: query, ctx: ctx, cancel: cancel}
}

func changesAccountScope(op string) bool {
	switch op {
	case "company.select", "company.create", "access.login", "access.logout", "access.resume",
		"access.register", "access.recover", "access.change-password", "access.finish-provisional", "access.reset-complete":
		return true
	default:
		return false
	}
}

func (c *AccountClient) Call(ctx context.Context, q Request) Response {
	ctx, cancel := context.WithTimeout(ctx, RequestBudget(q.Op))
	defer cancel()
	if collectorParallelRead(q.Op) || collectorPriority(q.Op) {
		return c.callConcurrent(ctx, q)
	}
	if !c.flow.LockContext(ctx) {
		return Response{Code: foundation.Deadline}
	}
	defer c.flow.Unlock()
	defer c.publishAccountState()
	if ctx.Err() != nil {
		return Response{Code: foundation.Deadline}
	}
	if changesAccountScope(q.Op) {
		c.accountState().cancel()
	}
	return c.callOrdered(ctx, q)
}

func (c *AccountClient) callConcurrent(ctx context.Context, q Request) Response {
	active := c.accountState()
	if active.ctx.Err() != nil {
		return Response{Code: foundation.ProfileChanged}
	}
	if q.Op == "access.bootstrap" {
		if active.query.session == "" {
			return c.recoverConcurrentCall(ctx, active, q, Response{Code: foundation.Unauthenticated})
		}
		r := c.exchangeScoped(ctx, active, Request{Op: "access.snapshot"})
		if r.Code != foundation.Unauthenticated && r.Code != foundation.ProfileChanged {
			return r
		}
		return c.recoverConcurrentCall(ctx, active, q, r)
	}
	r := c.exchangeScoped(ctx, active, q)
	if r.Code == foundation.Unauthenticated && retryableAfterResume(q) {
		return c.recoverConcurrentCall(ctx, active, q, r)
	}
	return r
}

func (c *AccountClient) exchangeScoped(ctx context.Context, active *accountCallState, q Request) Response {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(active.ctx, cancel)
	defer stop()
	defer cancel()
	q.Session, q.Profile, q.Activation = active.query.session, active.query.profile, active.query.activation
	r := c.exchange(ctx, q)
	if active.ctx.Err() != nil {
		return Response{Code: foundation.ProfileChanged}
	}
	return r
}

func (c *AccountClient) recoverConcurrentCall(ctx context.Context, active *accountCallState, q Request, r Response) Response {
	if !c.flow.LockContext(ctx) {
		return Response{Code: foundation.Deadline}
	}
	defer c.flow.Unlock()
	if active.ctx.Err() != nil {
		return Response{Code: foundation.ProfileChanged}
	}
	if ctx.Err() != nil {
		return Response{Code: foundation.Deadline}
	}
	defer c.publishAccountState()
	if q.Op == "access.bootstrap" {
		return c.bootstrap(ctx, q)
	}
	q.Session, q.Profile, q.Activation = active.query.session, active.query.profile, active.query.activation
	return c.retryAfterResume(ctx, q, q.Activation, r)
}
