package atlasclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/atlasserver"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRelinkDuringNetworkBackoffSyncsWithinSeconds(t *testing.T) {
	checkRelink(t, 0)
}

func TestRelinkCutsRateLimitWait(t *testing.T) {
	checkRelink(t, 429)
}

func linkFixture(t *testing.T, env *testEnv, invite string) atlassync.LinkStatus {
	t.Helper()
	env.server.AddInvite(invite, invite)
	st, code := env.svc.Link(t.Context(), env.compA, env.server.URL(), invite)
	if code != equipment.OK || !st.Linked {
		t.Fatalf("link: %s", code)
	}
	return st
}

func TestEnrollHasNoSyncTimestamp(t *testing.T) {
	st := linkFixture(t, newTestEnv(t, time.Now), "atlasci_enroll_only")
	if st.LastCallAt != "" {
		t.Fatalf("enroll counted as sync at %s", st.LastCallAt)
	}
}

func runBlockedWorker(t *testing.T, status int) (*testEnv, <-chan struct{}, func()) {
	t.Helper()
	env := newTestEnv(t, time.Now)
	env.svc.History = NewCallHistory()
	old := linkFixture(t, env, "atlasci_old_link")
	calls := make(chan struct{}, 8)
	if status == 429 {
		env.server.SetOverride(old.KeyID, &atlasserver.KeyOverride{Status: 429, RetryAfter: "120", ErrorCode: "RATE_LIMIT"})
	}
	client := &Client{HTTP: &http.Client{Transport: enrollTestTransport(func(r *http.Request) (*http.Response, error) {
		select {
		case calls <- struct{}{}:
		default:
		}
		if status == 0 && r.Header.Get("X-Atlas-Key") == old.KeyID {
			return nil, errors.New("offline")
		}
		return http.DefaultTransport.RoundTrip(r)
	})}}
	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault,
		Client: client, History: env.svc.History, IdlePollInterval: time.Minute,
	})
	w.attempt = 4
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); w.Run(ctx) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	waitStatus(t, env.svc, env.compA, func(st atlassync.LinkStatus) bool {
		return st.LastCallAt != "" && st.LastStatusCode == status && st.NextAttemptAt != ""
	})
	<-calls
	return env, calls, stop
}

func TestOutboxWakeDoesNotCutNetworkBackoff(t *testing.T) {
	env, calls, _ := runBlockedWorker(t, 0)
	assertQueueWaits(t, env, calls)
}

func assertQueueWaits(t *testing.T, env *testEnv, calls <-chan struct{}) {
	t.Helper()
	env.store.NotifyAtlasWake(t.Context(), env.compA)
	select {
	case <-calls:
		t.Fatal("queue cut retry delay")
	case <-time.After(150 * time.Millisecond):
	}
}

func checkRelink(t *testing.T, status int) {
	t.Helper()
	var logs bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(orig) })
	env, calls, stop := runBlockedWorker(t, status)
	if status == 429 {
		assertQueueWaits(t, env, calls)
	}
	if code := env.svc.Unlink(t.Context(), env.compA); code != equipment.OK {
		t.Fatal(code)
	}
	start := time.Now()
	fresh := linkFixture(t, env, "atlasci_new_link")
	select {
	case <-calls:
	case <-time.After(3 * time.Second):
		t.Fatal("new link still waiting after 3s")
	}
	st := waitStatus(t, env.svc, env.compA, func(st atlassync.LinkStatus) bool { return st.LastStatusCode == 200 && len(st.RecentCalls) > 0 })
	elapsed := time.Since(start)
	if elapsed > 3*time.Second || st.KeyID != fresh.KeyID || len(env.server.SyncsFor(fresh.KeyID)) == 0 {
		t.Fatalf("new sync after %v", elapsed)
	}
	env.store.NotifyAtlasWake(t.Context(), env.compA)
	waitStatus(t, env.svc, env.compA, func(st atlassync.LinkStatus) bool { return len(st.RecentCalls) >= 2 })
	stop()
	prefix := fmt.Sprintf("atlas event=first_sync company=%s key_id=%s status=200 after_link_ms=", env.compA, fresh.KeyID)
	if strings.Count(logs.String(), prefix) != 1 || strings.Count(logs.String(), "event=first_sync ") != 2 {
		t.Fatal("expected one first_sync per link")
	}
	_, tail, found := strings.Cut(logs.String(), prefix)
	var ms int64
	if _, err := fmt.Sscan(tail, &ms); !found || err != nil || ms < 0 || ms > 3000 {
		t.Fatal("invalid first_sync timing")
	}
	t.Logf("old_status=%d relink_to_confirmed_sync=%v after_link_ms=%d", status, elapsed, ms)
}
