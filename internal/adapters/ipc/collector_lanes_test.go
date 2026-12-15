package ipc

import (
	"context"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"infradesktop/internal/modules/foundation"
)

const relayFixtureRTT = 300 * time.Millisecond

var relayTabOperations = []string{
	"inventory.list", "inventory.get", "pppoe.current", "pppoe.ppp-list", "pppoe.sessions-list",
	"pppoe.summary", "radio.current", "radio.interface-aps", "config.list", "events.list",
}

type timedRelayReply struct {
	response Response
	err      error
	elapsed  time.Duration
}

func delayedRelay(t *testing.T, reply func(Request) (time.Duration, Response)) func(context.Context) (*relayProcess, error) {
	t.Helper()
	return func(context.Context) (*relayProcess, error) {
		client, server := net.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		stop := context.AfterFunc(ctx, func() { server.Close(); client.Close() })
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer stop()
			defer server.Close()
			defer cancel()
			serveDelayedRelay(ctx, server, reply)
		}()
		return newRelayProcess(cancel, client, client, func() error { <-done; return nil }), nil
	}
}

func serveDelayedRelay(ctx context.Context, conn net.Conn, answer func(Request) (time.Duration, Response)) {
	var active sync.WaitGroup
	var writer sync.Mutex
	ctx, cancel := context.WithCancel(ctx)
	defer active.Wait()
	defer cancel()
	for {
		body, err := readFrame(conn)
		if err != nil {
			return
		}
		var q Request
		if strict(body, &q) != nil {
			return
		}
		delay, reply := answer(q)
		reply.Version, reply.RequestID = 1, q.RequestID
		active.Go(func() {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			writer.Lock()
			defer writer.Unlock()
			if writeFrame(conn, reply) != nil {
				conn.Close()
			}
		})
	}
}

func submitRelay(t *testing.T, ctx context.Context, c *collectorClient, op string, out chan<- timedRelayReply) {
	t.Helper()
	id, err := RandomID()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		start := time.Now()
		r, err := c.exchange(ctx, Request{Op: op, RequestID: id})
		out <- timedRelayReply{r, err, time.Since(start)}
	}()
}

func relayBatchTime(t *testing.T, c *collectorClient) time.Duration {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	replies := make(chan timedRelayReply, len(relayTabOperations))
	start := time.Now()
	for _, op := range relayTabOperations {
		submitRelay(t, ctx, c, op, replies)
	}
	for range relayTabOperations {
		result := <-replies
		if result.err != nil || result.response.Code != foundation.OK {
			t.Fatalf("tab reply: %v, %s", result.err, result.response.Code)
		}
	}
	return time.Since(start)
}

func TestCollectorRelayCompletesTenReadsWithinTwoRTTs(t *testing.T) {
	connect := delayedRelay(t, func(q Request) (time.Duration, Response) {
		return relayFixtureRTT, Response{Code: foundation.OK, Data: &Data{Label: q.Op}}
	})
	serial := &collectorClient{}
	serial.command = serial.addLane(connect, 1)
	t.Cleanup(serial.close)
	old := relayBatchTime(t, serial)
	parallel := newCollectorClient(CollectorEndpoint{}, connect)
	t.Cleanup(parallel.close)
	now := relayBatchTime(t, parallel)
	t.Logf("RTT %v, 10 tabs: serial %v, parallel %v", relayFixtureRTT, old, now)
	if old <= 2*relayFixtureRTT || now > 2*relayFixtureRTT {
		t.Fatalf("ten-tab batch must finish within two RTTs only with parallel relays")
	}
}

func TestCollectorReadsReuseAvailableRelaysBetweenBursts(t *testing.T) {
	const burst = collectorRelayInFlight + 2
	var opened atomic.Int32
	connect := delayedRelay(t, func(Request) (time.Duration, Response) {
		return relayFixtureRTT, Response{Code: foundation.OK}
	})
	c := newCollectorClient(CollectorEndpoint{}, func(ctx context.Context) (*relayProcess, error) {
		opened.Add(1)
		return connect(ctx)
	})
	t.Cleanup(c.close)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	replies := make(chan timedRelayReply, burst)
	for run := range 2 {
		for _, op := range relayTabOperations[:burst] {
			submitRelay(t, ctx, c, op, replies)
		}
		for range burst {
			if r := <-replies; r.err != nil || r.response.Code != foundation.OK {
				t.Fatalf("read in burst %d: %v, %s", run, r.err, r.response.Code)
			}
		}
		if got := opened.Load(); got != 2 {
			t.Fatalf("burst %d opened %d relays; two have enough slots", run, got)
		}
	}
}

func TestCollectorStatusAndTrafficDoNotQueueBehindSlowReads(t *testing.T) {
	slow := make(chan struct{}, 10)
	connect := delayedRelay(t, func(q Request) (time.Duration, Response) {
		if collectorParallelRead(q.Op) {
			slow <- struct{}{}
			return 5 * time.Second, Response{Code: foundation.OK}
		}
		return relayFixtureRTT, Response{Code: foundation.OK}
	})
	assertSerialPriorityMiss(t, slow, connect)
	c := newCollectorClient(CollectorEndpoint{}, connect)
	t.Cleanup(c.close)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	tabs := make(chan timedRelayReply, len(relayTabOperations))
	for _, op := range relayTabOperations {
		submitRelay(t, ctx, c, op, tabs)
	}
	for range relayTabOperations {
		select {
		case <-slow:
		case <-ctx.Done():
			t.Fatal("ten slow reads did not reach the relay concurrently")
		}
	}
	status, traffic := priorityReplyTimes(t, ctx, c)
	t.Logf("10 slow reads at 5 s, 5 samples per operation: status p95=%v, rate p95=%v", status, traffic)
	if status > relayFixtureRTT+100*time.Millisecond || traffic > relayFixtureRTT+100*time.Millisecond {
		t.Fatal("status or rate exceeded RTT + 100ms")
	}
}

func assertSerialPriorityMiss(t *testing.T, slow <-chan struct{}, connect func(context.Context) (*relayProcess, error)) {
	t.Helper()
	serial := &collectorClient{}
	serial.command = serial.addLane(connect, 1)
	serial.priority = serial.command
	ctx, cancel := context.WithCancel(t.Context())
	defer serial.close()
	defer cancel()
	tabs := make(chan timedRelayReply, 1)
	submitRelay(t, ctx, serial, "inventory.list", tabs)
	select {
	case <-slow:
	case <-time.After(time.Second):
		t.Fatal("serial baseline read did not begin")
	}
	const target = relayFixtureRTT + 100*time.Millisecond
	limit, stop := context.WithTimeout(ctx, target)
	defer stop()
	status, rate := make(chan timedRelayReply, 1), make(chan timedRelayReply, 1)
	submitRelay(t, limit, serial, "collector.status", status)
	submitRelay(t, limit, serial, "pppoe.collect-status", rate)
	if st, rt := <-status, <-rate; st.err != context.DeadlineExceeded || rt.err != context.DeadlineExceeded {
		t.Fatalf("serial baseline unexpectedly reached priority within %v: %v %v", target, st.err, rt.err)
	}
	t.Logf("serial baseline under slow read: status and rate both missed %v", target)
}

func priorityReplyTimes(t *testing.T, ctx context.Context, c *collectorClient) (time.Duration, time.Duration) {
	t.Helper()
	status, rates := make([]time.Duration, 5), make([]time.Duration, 5)
	for i := range status {
		s, r := make(chan timedRelayReply, 1), make(chan timedRelayReply, 1)
		submitRelay(t, ctx, c, "collector.status", s)
		submitRelay(t, ctx, c, "pppoe.collect-status", r)
		for _, sample := range []struct {
			reply   timedRelayReply
			elapsed *time.Duration
		}{
			{<-s, &status[i]}, {<-r, &rates[i]},
		} {
			if sample.reply.err != nil || sample.reply.response.Code != foundation.OK {
				t.Fatalf("priority request failed: %v %s", sample.reply.err, sample.reply.response.Code)
			}
			*sample.elapsed = sample.reply.elapsed
		}
	}
	slices.Sort(status)
	slices.Sort(rates)
	return status[len(status)-1], rates[len(rates)-1]
}

func TestCollectorAccountCancelsThirtyTwoOldCompanyCalls(t *testing.T) {
	started := make(chan struct{}, 32)
	a := changingCompanyRelay(t, started)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if r := a.Call(ctx, Request{Op: "access.login", Name: "first", Remember: true}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	replies := make(chan Response, 32)
	for range cap(replies) {
		go func() { replies <- a.Call(ctx, Request{Op: "inventory.list", ExpectedProfile: "first"}) }()
	}
	for range cap(a.transport.relay.reads) {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("old-company reads did not occupy the relay lanes")
		}
	}
	if r := a.Call(ctx, Request{Op: "company.select", Name: "second"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	for range cap(replies) {
		if r := <-replies; r.Code != foundation.ProfileChanged || r.Data != nil {
			t.Fatalf("old-company request returned %s with data=%v", r.Code, r.Data != nil)
		}
	}
	r := a.Call(ctx, Request{Op: "inventory.list", ExpectedProfile: "second"})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Profile != "second" {
		t.Fatalf("request for the newly selected company did not enter the new scope: %s", r.Code)
	}
}

func TestCollectorAccountRecoversAfterFailedCompanyTransition(t *testing.T) {
	started := make(chan struct{}, 1)
	account := changingCompanyRelay(t, started)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if r := account.Call(ctx, Request{Op: "access.login", Name: "second", Remember: true}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	previous := account.accountState()
	if r := account.Call(ctx, Request{Op: "company.select", Name: "reject"}); r.Code != foundation.Unavailable {
		t.Fatal(r.Code)
	}
	if previous.ctx.Err() == nil {
		t.Fatal("the transition did not cancel the old read scope")
	}
	r := account.Call(ctx, Request{Op: "inventory.list", ExpectedProfile: "second"})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Profile != "second" {
		t.Fatalf("old company did not recover after failed selection: %s", r.Code)
	}
}

func changingCompanyRelay(t *testing.T, started chan<- struct{}) *AccountClient {
	t.Helper()
	a := NewAccountClient("", t.TempDir(), 0)
	a.transport.relay = newCollectorClient(CollectorEndpoint{}, delayedRelay(t, func(q Request) (time.Duration, Response) {
		data := &Data{ContractRevision: ProductRevision, Profile: q.Profile}
		switch q.Op {
		case "access.login", "company.select":
			if q.Name == "reject" {
				return 0, Response{Code: foundation.Unavailable}
			}
			data.Authenticated, data.Session, data.Activation = true, "session", q.Name
			data.Profile = q.Name
		case "inventory.list":
			if q.Profile != q.ExpectedProfile {
				return 0, Response{Code: foundation.ProfileChanged}
			}
			if q.Profile == "first" {
				started <- struct{}{}
				return 5 * time.Second, Response{Code: foundation.OK, Data: data}
			}
		}
		return 0, Response{Code: foundation.OK, Data: data}
	}))
	t.Cleanup(a.CloseCollectorRelay)
	return a
}

func TestCollectorReopensOnlyTheFailedLane(t *testing.T) {
	first := delayedRelay(t, func(Request) (time.Duration, Response) { return time.Hour, Response{} })
	healthy := delayedRelay(t, func(Request) (time.Duration, Response) { return 0, Response{Code: foundation.OK} })
	c := newCollectorClient(CollectorEndpoint{}, healthy)
	t.Cleanup(c.close)
	lane := c.lanes[2]
	failed, err := first(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	lane.current = failed
	priority, err := c.priority.process(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	failed.cancel()
	<-failed.done
	results := make(chan timedRelayReply, 1)
	submitRelay(t, t.Context(), c, "inventory.list", results)
	if result := <-results; result.err != nil || result.response.Code != foundation.OK {
		t.Fatalf("the closed lane did not reopen: %v %s", result.err, result.response.Code)
	}
	if reopened, _ := c.priority.process(t.Context()); reopened != priority || lane.current == failed {
		t.Fatal("recovery replaced an unrelated relay or retained the closed process")
	}
}

func TestCollectorRetriesTheReadAlreadyInFlightWhenTheRelayCloses(t *testing.T) {
	started := make(chan struct{})
	slow := delayedRelay(t, func(Request) (time.Duration, Response) {
		close(started)
		return time.Hour, Response{}
	})
	healthy := delayedRelay(t, func(Request) (time.Duration, Response) {
		return 0, Response{Code: foundation.OK}
	})
	var opened atomic.Int32
	lane := &collectorLane{slots: make(chan struct{}, 1), connect: func(ctx context.Context) (*relayProcess, error) {
		if opened.Add(1) == 1 {
			return slow(ctx)
		}
		return healthy(ctx)
	}}
	t.Cleanup(lane.close)
	ctx, cancel := context.WithTimeout(t.Context(), Budget)
	defer cancel()
	first, err := lane.process(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan timedRelayReply, 1)
	go func() {
		response, err := lane.exchange(ctx, Request{Version: 1, RequestID: "read", Op: "inventory.list"})
		result <- timedRelayReply{response: response, err: err}
	}()
	select {
	case <-started:
		first.cancel()
	case <-ctx.Done():
		t.Fatal("the read did not reach the original relay")
	}
	if reply := <-result; reply.err != nil || reply.response.Code != foundation.OK || opened.Load() != 2 {
		t.Fatalf("the original read did not recover with one new relay: %+v, opened=%d", reply, opened.Load())
	}
}

func TestCollectorRequestSkipsInvalidatedRelayBeforeItsProcessExits(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() { client.Close(); server.Close() })
	go serveDelayedRelay(t.Context(), server, func(Request) (time.Duration, Response) {
		return 0, Response{Code: foundation.Denied}
	})
	// Cancellation and subprocess exit are separate events. Leave the failing
	// transport writable until the test has sent a request to the lane.
	failed := newRelayProcess(func() {}, client, client, func() error { return nil })
	healthy := delayedRelay(t, func(Request) (time.Duration, Response) {
		return 0, Response{Code: foundation.OK}
	})
	lane := &collectorLane{current: failed, slots: make(chan struct{}, 1), connect: healthy}
	t.Cleanup(func() {
		client.Close()
		lane.close()
	})
	lane.invalidate(failed)
	ctx, cancel := context.WithTimeout(t.Context(), Budget)
	defer cancel()
	response, err := lane.exchange(ctx, Request{Version: 1, RequestID: "after-cancel", Op: "inventory.list"})
	if err != nil || response.Code != foundation.OK {
		t.Fatalf("new request reached the cancelled relay: %s (%v)", response.Code, err)
	}
	if failed.ended() {
		t.Fatal("fixture failed to keep the old process alive during the request")
	}
}

func TestCountersBypassFullReadPool(t *testing.T) {
	started := make(chan struct{}, 12)
	c := newCollectorClient(CollectorEndpoint{}, delayedRelay(t, func(q Request) (time.Duration, Response) {
		if q.Op == "inventory.list" {
			started <- struct{}{}
			return 6 * time.Second, Response{Code: foundation.OK}
		}
		return relayFixtureRTT, Response{Code: foundation.OK}
	}))
	defer c.close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	out := make(chan timedRelayReply, 13)
	for range cap(started) {
		submitRelay(t, ctx, c, "inventory.list", out)
	}
	for range cap(started) {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("read pool did not fill")
		}
	}
	submitRelay(t, ctx, c, "inventory.counters", out)
	r := <-out
	if r.err != nil || r.response.Code != foundation.OK || r.elapsed > 5*time.Second {
		t.Fatalf("counters blocked: %v", r)
	}
	t.Logf("counters: %v", r.elapsed)
}
