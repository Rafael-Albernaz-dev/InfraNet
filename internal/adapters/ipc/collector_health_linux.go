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
	return c.collectorLaneReader(lifetime, "collector.status")
}

// CollectorReadHealthReader reads the 24h collection health snapshot on a
// parallel read lane so it never delays status or interactive requests.
func (c *AccountClient) CollectorReadHealthReader(lifetime context.Context) func(context.Context, CollectorHealthQuery) Response {
	return c.collectorLaneReader(lifetime, "collector.health")
}

func (c *AccountClient) collectorLaneReader(lifetime context.Context, op string) func(context.Context, CollectorHealthQuery) Response {
	return func(ctx context.Context, query CollectorHealthQuery) Response {
		ctx, cancel := context.WithTimeout(ctx, Budget)
		stop := context.AfterFunc(lifetime, cancel)
		defer stop()
		defer cancel()
		return c.exchange(ctx, Request{
			Op: op, Collector: &CollectorInput{},
			Session: query.session, Profile: query.profile, Activation: query.activation,
		})
	}
}

func (c *AccountClient) AtlasExchange(ctx context.Context, query CollectorHealthQuery, op string, in AtlasInput) Response {
	ctx, cancel := context.WithTimeout(ctx, RequestBudget(op))
	defer cancel()
	return c.exchange(ctx, Request{
		Op: op, Atlas: &in,
		Session: query.session, Profile: query.profile, Activation: query.activation,
		ExpectedProfile: query.profile, ExpectedActivation: query.activation,
	})
}
