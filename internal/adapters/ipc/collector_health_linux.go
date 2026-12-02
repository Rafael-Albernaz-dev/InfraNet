package ipc

import "context"

// CollectorHealthQuery captures the interactive authorization without sharing
// its mutable account client or opening another account session.
type CollectorHealthQuery struct {
	session, profile, activation string
}

func (c *AccountClient) CollectorHealthQuery() CollectorHealthQuery {
	return CollectorHealthQuery{c.session, c.profile, c.activation}
}

// CollectorHealthReader owns a separate relay for status requests on the same
// pinned machine identity. Closing it cannot cancel an interactive request.
func (c *AccountClient) CollectorHealthReader(lifetime context.Context) func(context.Context, CollectorHealthQuery) Response {
	return c.collectorLaneReader(lifetime, "collector.status")
}

// CollectorReadHealthReader reads the 24h collection health snapshot on an
// independent relay so it never blocks interactive equipment requests.
func (c *AccountClient) CollectorReadHealthReader(lifetime context.Context) func(context.Context, CollectorHealthQuery) Response {
	return c.collectorLaneReader(lifetime, "collector.health")
}

func (c *AccountClient) collectorLaneReader(lifetime context.Context, op string) func(context.Context, CollectorHealthQuery) Response {
	client := NewAccountClient(c.transport.dir, c.dir, c.transport.uid)
	if relay := c.transport.relay; relay != nil {
		client.transport.relay = &collectorClient{endpoint: relay.endpoint, lock: make(chan struct{}, 1)}
		context.AfterFunc(lifetime, client.CloseCollectorRelay)
	}
	return func(ctx context.Context, query CollectorHealthQuery) Response {
		ctx, cancel := context.WithTimeout(ctx, Budget)
		defer cancel()
		return client.exchange(ctx, Request{
			Op: op, Collector: &CollectorInput{},
			Session: query.session, Profile: query.profile, Activation: query.activation,
		})
	}
}
