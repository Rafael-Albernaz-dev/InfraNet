package atlasclient

import (
	"context"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/atlasserver"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestNetworkServiceEndToEndLifecycleAgainstAtlasServer(t *testing.T) {
	env := newTestEnv(t, time.Now)
	hist := NewCallHistory()
	env.svc.History = hist
	env.server.AddInvite("atlasci_e2e_secret", "Provedor E2E")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Link and start Worker.
	tLink := time.Now()
	st, code := env.svc.LinkAs(ctx, env.compA, env.server.URL(), "atlasci_e2e_secret", "admin-01")
	if code != equipment.OK || !st.Linked || st.LinkedBy != "admin-01" {
		t.Fatalf("LinkAs failed: %+v (%s)", st, code)
	}
	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault,
		Client: env.svc.Client, History: hist,
		SessionsInterval: 2 * time.Minute, IdlePollInterval: 50 * time.Millisecond,
	})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); w.Run(ctx) }()

	// 2. Wait for "Enviando" (OK) and measure elapsed time.
	waitStatus(t, env.svc, env.compA, func(s atlassync.LinkStatus) bool {
		return s.State == "OK" && len(s.RecentCalls) >= 1
	})
	timeToSending := time.Since(tLink)

	// 3. Simulate server outage (503) and enqueue events + session changes.
	env.server.SetOverride(st.KeyID, &atlasserver.KeyOverride{
		Status: http.StatusServiceUnavailable, ErrorCode: "UNAVAILABLE",
	})
	nowStr := time.Now().UTC().Format(time.RFC3339)
	_ = env.store.AddAtlasEvents(ctx, env.compA, []atlassync.EventItem{
		{EventID: "ev_e2e_1", DeviceID: "d1", Kind: atlassync.EventOffline, StartedAt: nowStr},
		{EventID: "ev_e2e_2", DeviceID: "d2", Kind: atlassync.EventReboot, StartedAt: nowStr},
	})
	_ = env.store.AddAtlasSessionChanges(ctx, env.compA, []atlassync.SessionChange{
		{
			ChangeID: SHA256Hex("d1|cli.e2e|DOWN|" + nowStr), Login: "cli.e2e",
			ConcentratorID: "d1", Change: atlassync.SessionChangeDown, At: nowStr, ObservedAt: nowStr,
		},
	})
	env.store.NotifyAtlasWake(ctx, env.compA)

	outageStatus := waitStatus(t, env.svc, env.compA, func(s atlassync.LinkStatus) bool {
		return s.State == "ATLAS_FORA" && s.QueueSize >= 3 && s.PendingEvents == 2 && s.PendingSessionChanges == 1
	})

	// 4. Bring server back and verify queue drains to 0 automatically via wake.
	env.server.SetOverride(st.KeyID, nil)
	env.store.NotifyAtlasWake(ctx, env.compA)

	recovered := waitStatus(t, env.svc, env.compA, func(s atlassync.LinkStatus) bool {
		return s.State == "OK" && s.QueueSize == 0
	})
	cancel()
	wg.Wait()

	t.Logf("E2E_METRICS time_to_sending=%v outage_queue=%d(ev=%d,ch=%d) recovered_queue=%d recent_calls=%d",
		timeToSending, outageStatus.QueueSize, outageStatus.PendingEvents,
		outageStatus.PendingSessionChanges, recovered.QueueSize, len(recovered.RecentCalls))
}

func TestLinkSurvivesIPCDeadlineWhenEnrollTakesFourSeconds(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_slow_secret", "Provedor Lento")
	env.server.SetEnrollDelay(4 * time.Second)

	ipcCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	st, code := env.svc.LinkAs(ipcCtx, env.compA, env.server.URL(), "atlasci_slow_secret", "admin-01")
	if code != equipment.OK || !st.Linked || st.AccountName != "Provedor Lento" {
		t.Fatalf("expected link to persist despite 3s IPC deadline, got %+v (%s)", st, code)
	}
	if ipcCtx.Err() == nil {
		t.Fatalf("expected caller IPC context to have expired during 4s enroll")
	}
	check, code := env.svc.Status(context.Background(), env.compA)
	if code != equipment.OK || !check.Linked || check.KeyID != st.KeyID {
		t.Fatalf("expected persisted linked status after slow enroll, got %+v (%s)", check, code)
	}
}

func waitStatus(
	t *testing.T, svc *Service, company string, pred func(atlassync.LinkStatus) bool,
) atlassync.LinkStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last atlassync.LinkStatus
	for time.Now().Before(deadline) {
		st, code := svc.Status(context.Background(), company)
		if code == equipment.OK {
			last = st
			if pred(st) {
				return st
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for expected status; last=%+v", last)
	return last
}
