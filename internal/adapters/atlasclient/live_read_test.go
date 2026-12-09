package atlasclient

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type manualPPPReads struct {
	requests chan time.Time
	updates  chan struct{}
	reads    map[string]pulse.PPPReading
}

func (m *manualPPPReads) RequestPPPReads(_ string, _ []string, after time.Time) { m.requests <- after }
func (m *manualPPPReads) PPPReads(_ string, _ []string) (map[string]pulse.PPPReading, <-chan struct{}) {
	select {
	case <-m.updates:
		return m.reads, m.updates
	default:
		return nil, m.updates
	}
}

func TestLiveReadCollectsFreshResultsWithoutPausingSync(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	env := newTestEnv(t, func() time.Time { return now })
	const invite = "atlasci_fixture_live_read"
	env.server.AddInvite(invite, "Provedor de teste")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, code := env.svc.Link(ctx, env.compA, env.server.URL(), invite)
	if code != equipment.OK {
		t.Fatal(code)
	}
	seedLiveReadCatalog(t, env, now)
	live := &manualPPPReads{requests: make(chan time.Time, 32), updates: make(chan struct{})}
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client,
		Now: func() time.Time { return now }, LiveRead: live})
	requests := []atlassync.SyncRequest{
		{Type: "LIVE_READ", RequestID: "online", Login: "fixture.online", ExpiresAt: now.Add(time.Minute).Format(time.RFC3339)},
		{Type: "LIVE_READ", RequestID: "offline", Login: "fixture.offline", ExpiresAt: now.Add(time.Minute).Format(time.RFC3339)},
		{Type: "LIVE_READ", RequestID: "absent", Login: "fixture.absent", ExpiresAt: now.Add(time.Minute).Format(time.RFC3339)},
	}
	for _, req := range append(requests, requests[0]) {
		env.server.EnqueueRequest(st.KeyID, req)
	}
	if wait, wake := w.Step(ctx); wait != 10*time.Second || !wake {
		t.Fatalf("pending LIVE_READ changed pulse cadence: %v %v", wait, wake)
	}
	awaitLiveReadRequests(t, live, len(requests), now)
	w.Step(ctx)
	if calls := env.server.SyncsFor(st.KeyID); len(calls) != 2 || len(calls[1].Payload.LiveReadResults) != 0 {
		t.Fatal("worker must send a pulse without using the old stored session")
	}
	wake := env.store.AtlasWake(ctx, env.compA)
	drainLiveReadWake(wake)
	fresh := now.Add(time.Second)
	live.reads = map[string]pulse.PPPReading{
		"dev_000": {Started: fresh, ObservedAt: fresh, Rows: []equipment.PPRow{
			{Login: "fixture.online", State: "ONLINE", Address: "198.51.100.42", Caller: "02:00:00:00:00:42"},
		}},
	}
	close(live.updates)
	results := collectLiveReadResults(t, ctx, w, env, st.KeyID, len(requests))
	assertLiveReadResults(t, results, fresh)
	after, _ := env.svc.Status(ctx, env.compA)
	if after.LiveReadNotFound != 1 {
		t.Fatalf("expected one definitive negative, got %d", after.LiveReadNotFound)
	}
}

func seedLiveReadCatalog(t *testing.T, env *testEnv, now time.Time) {
	t.Helper()
	db := openCompanyDBForTest(t, env)
	seedScaleCompanyDB(t, db, env.compA, now, 1, 0)
	// ignored: only the SQL error is needed to seed the fully collected test catalog.
	_, err := db.Exec(`INSERT INTO ppp_catalog VALUES('dev_000', ?, 0, ?)`, now.Format(time.RFC3339Nano),
		`[{"kind":"secret","name":"fixture.offline"}]`)
	if err != nil {
		t.Fatal(err)
	}
}

func awaitLiveReadRequests(t *testing.T, live *manualPPPReads, count int, at time.Time) {
	t.Helper()
	for i := 0; i < count; i++ {
		select {
		case after := <-live.requests:
			if !after.Equal(at) {
				t.Fatalf("unexpected observation threshold %v", after)
			}
		case <-time.After(time.Second):
			t.Fatal("LIVE_READ was not scheduled")
		}
	}
}

func drainLiveReadWake(wake <-chan struct{}) {
	select {
	case <-wake:
	default:
	}
}

func collectLiveReadResults(
	t *testing.T, ctx context.Context, w *Worker, env *testEnv, key string, count int,
) map[string]atlassync.LiveReadResult {
	t.Helper()
	results := map[string]atlassync.LiveReadResult{}
	wake := env.store.AtlasWake(ctx, env.compA)
	deadline := time.After(3 * time.Second)
	read := 0
	for len(results) < count {
		select {
		case <-wake:
		case <-deadline:
			t.Fatalf("missing outbox wake for %d results", count-len(results))
		}
		w.Step(ctx)
		calls := env.server.SyncsFor(key)
		for _, call := range calls[read:] {
			for _, item := range call.Payload.LiveReadResults {
				if _, duplicate := results[item.RequestID]; duplicate {
					t.Fatalf("duplicate result %s", item.RequestID)
				}
				results[item.RequestID] = item
			}
		}
		read = len(calls)
	}
	return results
}

func assertLiveReadResults(t *testing.T, results map[string]atlassync.LiveReadResult, fresh time.Time) {
	t.Helper()
	online, offline, absent := results["online"], results["offline"], results["absent"]
	if online.Status != atlassync.LiveReadDone || online.Session == nil || online.Session.State != atlassync.SessionOnline ||
		online.Session.ObservedAt != fresh.Format(time.RFC3339Nano) || online.Session.IPAddress == nil ||
		*online.Session.IPAddress != "198.51.100.42" || online.Session.CallerID == nil || *online.Session.CallerID != "02:00:00:00:00:42" {
		t.Fatalf("incorrect online result: %+v", online.Session)
	}
	if offline.Status != atlassync.LiveReadDone || offline.Session == nil || offline.Session.State != atlassync.SessionOffline ||
		offline.Session.IPAddress != nil {
		t.Fatalf("incorrect offline result: %+v", offline.Session)
	}
	if absent.Status != atlassync.LiveReadNotFound || absent.Session != nil {
		t.Fatalf("incorrect absent result: %+v", absent)
	}
}

func TestLiveReadRequiresNewCompleteEvidenceForAbsence(t *testing.T) {
	now := time.Now()
	req := liveReadRequest{login: "fixture.absent", received: now}
	targets := []liveReadTarget{{id: "first", complete: true}, {id: "second"}}
	fresh := pulse.PPPReading{Started: now.Add(time.Second), ObservedAt: now.Add(2 * time.Second)}
	reads := map[string]pulse.PPPReading{"first": fresh, "second": {Started: now}}
	if _, ready := evaluateLiveRead(req, targets, reads); ready {
		t.Fatal("must wait for a second reading that started later than the request")
	}
	reads["second"] = fresh
	if got, ready := evaluateLiveRead(req, targets, reads); !ready || got.problem != catalogGap {
		t.Fatalf("incomplete catalog returned %+v", got)
	}
	fresh.Failed = true
	reads["second"] = fresh
	if got, ready := evaluateLiveRead(req, targets, reads); !ready || got.problem != readFailed {
		t.Fatalf("failed reading returned %+v", got)
	}
}

func TestLiveReadDiscardsResultsOnExpiry(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	const invite = "atlasci_live_read_expiry_fixture"
	env.server.AddInvite(invite, "Provedor de teste")
	ctx := context.Background()
	st, _ := env.svc.Link(ctx, env.compA, env.server.URL(), invite)
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock})
	expires := now.Add(liveReadLead)
	w.completeLiveRead(ctx, liveReadRequest{key: st.KeyID, id: "expiring", received: now, expires: expires})
	batch, code := env.store.LoadAtlasOutbox(ctx, env.compA, now)
	if code != equipment.OK || len(batch.LiveReadResults) != 1 || batch.LiveReadResults[0].Status != atlassync.LiveReadFailed ||
		batch.LiveReadResults[0].ErrorCode != readTimeout || !batch.LiveReadExpiresAt.Equal(expires) {
		t.Fatalf("expected sanitized timeout result during the five-second lead, got %+v (%s)", batch, code)
	}
	body, err := json.Marshal(batch.LiveReadResults[0])
	if err != nil || string(body) != `{"request_id":"expiring","status":"FAILED","error_code":"READ_TIMEOUT"}` {
		t.Fatalf("unexpected wire response %s, err=%v", body, err)
	}
	now = expires
	w.Step(ctx)
	calls := env.server.SyncsFor(st.KeyID)
	if len(calls) != 1 || len(calls[0].Payload.LiveReadResults) != 0 {
		t.Fatal("expired results must be pruned on the real send path")
	}
}
