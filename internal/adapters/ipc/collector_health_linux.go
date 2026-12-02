package ipc

import "context"

// CollectorHealthQuery captures the interactive authorization without sharing
// its mutable account client or opening another account session.
type CollectorHealthQuery struct {
	session, profile, activation string
}

func (c *AccountClient) CollectorHealthQuery() CollectorHealthQuery {
	return c.accountState().query
}

// CollectorHealthReader shares the reserved status relay on the pinned machine identity.
func (c *AccountClient) CollectorHealthReader(lifetime context.Context) func(context.Context, CollectorHealthQuery) Response {
	return func(ctx context.Context, query CollectorHealthQuery) Response {
		ctx, cancel := context.WithTimeout(ctx, Budget)
		stop := context.AfterFunc(lifetime, cancel)
		defer stop()
		defer cancel()
		return c.exchange(ctx, Request{
			Op: "collector.status", Collector: &CollectorInput{},
			Session: query.session, Profile: query.profile, Activation: query.activation,
		})
	}
}
