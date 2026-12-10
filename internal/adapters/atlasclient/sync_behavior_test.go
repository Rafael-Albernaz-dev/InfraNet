package atlasclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/atlasserver"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type testEnv struct {
	store  *storage.Store
	vault  *vault.Vault
	svc    *Service
	server *atlasserver.Server
	dir    string
	compA  string
	compB  string
}

func newTestEnv(t *testing.T, clock func() time.Time) *testEnv {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := storage.OpenCollector(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() }) // ignored: test cleanup.
	master := make([]byte, 32)
	if _, err = rand.Read(master); err != nil {
		t.Fatal(err)
	}
	v := vault.New(func() ([]byte, error) { return append([]byte(nil), master...), nil })
	compA, compB := seedTwoCompanies(t, st)
	srv := atlasserver.New()
	srv.Now = clock
	t.Cleanup(srv.Close)
	svc := &Service{
		Store: st, Vault: v, Client: &Client{Now: clock},
		CollectorVersion: "0.7.4", CollectorName: "collector-test", Now: clock,
	}
	return &testEnv{store: st, vault: v, svc: svc, server: srv, dir: dir, compA: compA, compB: compB}
}

func seedTwoCompanies(t *testing.T, st *storage.Store) (string, string) {
	t.Helper()
	ctx := context.Background()
	acc := access.New(st, security.Crypto{}, time.Now, uint32(os.Getuid()), "act-1", st)
	_, code := acc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "access.register", Name: "Admin", Password: "password-12345",
		Owner: "test-owner",
	})
	if code != access.OK {
		t.Fatalf("access.register failed: %s", code)
	}
	res, code := acc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "access.login", Name: "Admin", Password: "password-12345",
		Owner: "test-owner",
	})
	if code != access.OK {
		t.Fatalf("access.login failed: %s", code)
	}
	compA := "11111111-1111-4111-8111-111111111111"
	resA, code := acc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "company.create", Session: res.Session, Owner: "test-owner",
		Profile: res.Profile, Activation: res.Activation,
		ExpectedProfile: res.Profile, ExpectedActivation: res.Activation,
		Name: "Empresa Alpha", Operation: compA,
	})
	if code != access.OK {
		t.Fatalf("company.create A failed: %s", code)
	}
	compB := "22222222-2222-4222-8222-222222222222"
	_, code = acc.Handle(ctx, uint32(os.Getuid()), access.Command{
		Op: "company.create", Session: res.Session, Owner: "test-owner",
		Profile: resA.Profile, Activation: resA.Activation,
		ExpectedProfile: resA.Profile, ExpectedActivation: resA.Activation,
		Name: "Empresa Beta", Operation: compB,
	})
	if code != access.OK {
		t.Fatalf("company.create B failed: %s", code)
	}
	for _, id := range []string{compA, compB} {
		if _, err := st.OpenCollectionCompany(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	return compA, compB
}

func TestUnlinkedCompanySendsNoTraffic(t *testing.T) {
	env := newTestEnv(t, time.Now)
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	w.Step(context.Background())
	if env.server.TotalCalls() != 0 {
		t.Fatalf("unlinked company must make 0 calls, got %d", env.server.TotalCalls())
	}
}

func TestLinkEnrollSealsKeyAndRedactsSecretsFromLogAndDB(t *testing.T) {
	env := newTestEnv(t, time.Now)
	invite := "atlasci_testpref_supersecretinvite999"
	env.server.AddInvite(invite, "Provedor Seguro")
	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(origOut) })

	st, code := env.svc.Link(context.Background(), env.compA, env.server.URL(), invite)
	if code != equipment.OK || !st.Linked || st.KeyID == "" || st.AccountName != "Provedor Seguro" {
		t.Fatalf("Link failed: code=%s status=%+v", code, st)
	}
	rec, code := env.store.ReadAtlasLink(context.Background(), env.compA)
	if code != equipment.OK || rec == nil || len(rec.SealedPrivateKey) == 0 {
		t.Fatalf("ReadAtlasLink failed: code=%s", code)
	}
	inst, wrapped, _ := env.store.AtlasVaultContext(context.Background(), env.compA)
	priv, code := env.vault.OpenAtlasKey(inst, env.compA, rec.KeyID, rec.SealedPrivateKey, wrapped)
	if code != equipment.OK {
		t.Fatalf("OpenAtlasKey failed: %s", code)
	}
	assertNoSecretLeak(t, env, invite, priv, logBuf.String(), st)
}

func assertNoSecretLeak(t *testing.T, env *testEnv, invite string, priv []byte, logs string, st atlassync.LinkStatus) {
	t.Helper()
	privB64 := base64.StdEncoding.EncodeToString(priv)
	if strings.Contains(logs, invite) || strings.Contains(logs, privB64) {
		t.Fatal("invite or private key leaked into log")
	}
	statusJSON, _ := json.Marshal(st)
	if strings.Contains(string(statusJSON), invite) || strings.Contains(string(statusJSON), privB64) {
		t.Fatal("invite or private key leaked into status")
	}
	dbBytes, err := os.ReadFile(filepath.Join(env.dir, "companies", env.compA+".db"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(dbBytes, []byte(invite)) || bytes.Contains(dbBytes, priv) {
		t.Fatal("invite or plaintext private key found in SQLite file")
	}
}

func TestNonLoopbackHTTPRejectedWithoutNetworkCall(t *testing.T) {
	env := newTestEnv(t, time.Now)
	_, code := env.svc.Link(context.Background(), env.compA, "http://192.0.2.10:8080", "atlasci_a_b")
	if code != equipment.Invalid {
		t.Fatalf("expected Invalid for non-loopback http, got %s", code)
	}
	if env.server.TotalCalls() != 0 {
		t.Fatalf("expected 0 calls, got %d", env.server.TotalCalls())
	}
}

func TestTwoCompaniesUseDistinctKeysAndIndependentSyncs(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_a_secret1", "Provedor A")
	env.server.AddInvite("atlasci_b_secret2", "Provedor B")
	ctx := context.Background()
	stA, codeA := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_a_secret1")
	stB, codeB := env.svc.Link(ctx, env.compB, env.server.URL(), "atlasci_b_secret2")
	if codeA != equipment.OK || codeB != equipment.OK || stA.KeyID == stB.KeyID {
		t.Fatalf("expected 2 distinct keys: A=%+v (%s) B=%+v (%s)", stA, codeA, stB, codeB)
	}
	wA := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	wB := NewWorker(WorkerConfig{Company: env.compB, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	wA.Step(ctx)
	wB.Step(ctx)
	syncsA := env.server.SyncsFor(stA.KeyID)
	syncsB := env.server.SyncsFor(stB.KeyID)
	if len(syncsA) != 1 || len(syncsB) != 1 {
		t.Fatalf("expected 1 sync per key, got A=%d B=%d", len(syncsA), len(syncsB))
	}
	if syncsA[0].KeyID != stA.KeyID || syncsB[0].KeyID != stB.KeyID {
		t.Fatalf("key mismatch: A=%s B=%s", syncsA[0].KeyID, syncsB[0].KeyID)
	}
}

func TestSessionDropArrivesImmediatelyWithReasonAndLatency(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_drop_secret", "Provedor Drop")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, code := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_drop_secret")
	if code != equipment.OK {
		t.Fatal(code)
	}
	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client,
		SessionsInterval: 2 * time.Minute,
	})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); w.Run(ctx) }()
	waitForSyncCount(t, env.server, st.KeyID, 1)

	reason := "peer not responding"
	obsAt := time.Now().UTC().Format(time.RFC3339)
	tStart := time.Now()
	if code = env.store.AddAtlasSessionChanges(ctx, env.compA, []atlassync.SessionChange{{
		ChangeID: SHA256Hex("dev_1|cli.drop|DOWN|" + obsAt), Login: "cli.drop", ConcentratorID: "dev_1",
		Change: atlassync.SessionChangeDown, At: obsAt, Reason: &reason, ObservedAt: obsAt,
	}}); code != equipment.OK {
		t.Fatal(code)
	}
	found, rec := waitForSessionChange(t, env.server, st.KeyID, "cli.drop")
	latency := time.Since(tStart)
	cancel()
	wg.Wait()

	if found.Change != atlassync.SessionChangeDown || found.Reason == nil || *found.Reason != reason {
		t.Fatalf("unexpected DOWN change: %+v", found)
	}
	if rec.Payload.SessionsSnapshot != nil {
		t.Fatal("session change must arrive without waiting for 2-min snapshot")
	}
	t.Logf("MEASURED_PPP_CHANGE_LATENCY=%v", latency)
}

func TestSyncSendsCollectorVersionWithSnapshotAndEmptyPulse(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	const invite = "atlasci_sync_version"
	env.server.AddInvite(invite, "Provedor de teste")
	ctx := context.Background()
	link, code := env.svc.Link(ctx, env.compA, env.server.URL(), invite)
	if code != equipment.OK {
		t.Fatal(code)
	}
	seedScaleCompanyDB(t, openCompanyDBForTest(t, env), env.compA, now, 1, 1)
	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client,
		Now: clock, CollectorVersion: env.svc.CollectorVersion,
	})
	w.Step(ctx)
	now = now.Add(10 * time.Second)
	w.Step(ctx)
	calls := env.server.SyncsFor(link.KeyID)
	if len(calls) != 2 {
		t.Fatalf("expected snapshot and pulse, got %d calls", len(calls))
	}
	snapshot, pulse := calls[0].Payload, calls[1].Payload
	if snapshot.SessionsSnapshot == nil || len(snapshot.SessionsSnapshot.Items) != 1 {
		t.Fatal("expected a session snapshot in the first sync")
	}
	if pulse.SessionsSnapshot != nil || pulse.InventorySnapshot != nil || len(pulse.Events) != 0 ||
		len(pulse.SessionChanges) != 0 || len(pulse.LiveReadResults) != 0 {
		t.Fatal("expected an empty pulse in the second sync")
	}
	for i, call := range calls {
		if p := call.Payload; p.CollectorVersion != env.svc.CollectorVersion || p.ContractVersion != "1.0" {
			t.Errorf("sync #%d collector version = %q, contract = %q; want %q and 1.0",
				i+1, p.CollectorVersion, p.ContractVersion, env.svc.CollectorVersion)
		}
	}
}

func TestOutageForOneHourSendsLatestSnapshotAndAllPendingWithoutDuplicates(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	env.server.AddInvite("atlasci_outage_secret", "Provedor Outage")
	ctx := context.Background()
	st, code := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_outage_secret")
	if code != equipment.OK {
		t.Fatal(code)
	}
	env.server.SetOverride(st.KeyID, &atlasserver.KeyOverride{Status: http.StatusServiceUnavailable, ErrorCode: "UNAVAILABLE"})
	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock,
	})
	_ = env.store.PutAtlasSessionsSnapshot(ctx, env.compA, []atlassync.SessionsSnapshot{
		{SnapshotID: "snap_1", ObservedAt: now.Format(time.RFC3339), Part: 1, Parts: 1},
	})
	_ = env.store.AddAtlasEvents(ctx, env.compA, []atlassync.EventItem{
		{EventID: "ev_1", DeviceID: "d1", Kind: atlassync.EventOffline, StartedAt: now.Format(time.RFC3339)},
	})
	w.Step(ctx)

	now = now.Add(time.Hour)
	_ = env.store.PutAtlasSessionsSnapshot(ctx, env.compA, []atlassync.SessionsSnapshot{
		{SnapshotID: "snap_2", ObservedAt: now.Format(time.RFC3339), Part: 1, Parts: 1},
	})
	_ = env.store.AddAtlasEvents(ctx, env.compA, []atlassync.EventItem{
		{EventID: "ev_2", DeviceID: "d1", Kind: atlassync.EventOnline, StartedAt: now.Format(time.RFC3339)},
	})
	env.server.SetOverride(st.KeyID, nil)
	w.Step(ctx)

	syncs := env.server.SyncsFor(st.KeyID)
	if len(syncs) != 1 {
		t.Fatalf("expected 1 accepted sync after recovery, got %d", len(syncs))
	}
	p := syncs[0].Payload
	if p.SessionsSnapshot == nil || p.SessionsSnapshot.ObservedAt != now.Format(time.RFC3339) {
		t.Fatalf("expected latest snapshot at %s, got %+v", now.Format(time.RFC3339), p.SessionsSnapshot)
	}
	if len(p.Events) != 2 || p.Sequence < 2 {
		t.Fatalf("expected 2 accumulated events and increasing seq >= 2, got events=%d seq=%d", len(p.Events), p.Sequence)
	}
}

func TestRevoked403StopsSendingAndPreservesQueue(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_rev_secret", "Provedor Rev")
	ctx := context.Background()
	st, _ := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_rev_secret")
	evKeep := atlassync.EventItem{
		EventID: "ev_keep", DeviceID: "d1", Kind: atlassync.EventOffline, StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	_ = env.store.AddAtlasEvents(ctx, env.compA, []atlassync.EventItem{evKeep})
	env.server.RevokeKey(st.KeyID)
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	w.Step(ctx)
	callsAfter403 := env.server.TotalCalls()
	w.Step(ctx)
	if env.server.TotalCalls() != callsAfter403 {
		t.Fatalf("worker must not call Atlas after 403")
	}
	after, _ := env.svc.Status(ctx, env.compA)
	if after.State != "REVOGADO" || after.QueueSize == 0 {
		t.Fatalf("expected REVOGADO with preserved queue, got %+v", after)
	}
}

func TestContractError422DropsBatchAndMarksState(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_422_secret", "Provedor 422")
	ctx := context.Background()
	st, _ := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_422_secret")
	evBad := atlassync.EventItem{
		EventID: "ev_bad", DeviceID: "d1", Kind: atlassync.EventOffline, StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	_ = env.store.AddAtlasEvents(ctx, env.compA, []atlassync.EventItem{evBad})
	env.server.SetOverride(st.KeyID, &atlasserver.KeyOverride{
		Status: http.StatusUnprocessableEntity, ErrorCode: "FORBIDDEN_FIELD", Once: true,
	})
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	w.Step(ctx)
	after, _ := env.svc.Status(ctx, env.compA)
	if after.State != "ERRO_CONTRATO" || after.QueueSize != 0 {
		t.Fatalf("expected ERRO_CONTRATO with dropped queue, got %+v", after)
	}
}

func TestRateLimit429HonorsRetryAfter(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_429_secret", "Provedor 429")
	ctx := context.Background()
	st, _ := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_429_secret")
	env.server.SetOverride(st.KeyID, &atlasserver.KeyOverride{
		Status: http.StatusTooManyRequests, ErrorCode: "RATE_LIMIT", RetryAfter: "120", Once: true,
	})
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	wait, allowWake := w.Step(ctx)
	if wait != 120*time.Second || allowWake {
		t.Fatalf("expected 120s wait without early wake, got wait=%v allowWake=%v", wait, allowWake)
	}
}

func TestUnlinkDeletesKeyAndStopsSending(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_unlink_secret", "Provedor Unlink")
	ctx := context.Background()
	_, _ = env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_unlink_secret")
	if code := env.svc.Unlink(ctx, env.compA); code != equipment.OK {
		t.Fatalf("Unlink failed: %s", code)
	}
	rec, _ := env.store.ReadAtlasLink(ctx, env.compA)
	if rec != nil {
		t.Fatal("expected link and sealed key to be deleted")
	}
	calls := env.server.TotalCalls()
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	w.Step(ctx)
	if env.server.TotalCalls() != calls {
		t.Fatal("worker must not call Atlas after unlink")
	}
}

func TestFiveThousandSessionsGzipSizeWithinContract(t *testing.T) {
	env := newTestEnv(t, time.Now)
	env.server.AddInvite("atlasci_5k_secret", "Provedor 5K")
	ctx := context.Background()
	st, _ := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_5k_secret")
	now := time.Now().UTC()
	rows := make([]equipment.PPRow, 5000)
	for i := range rows {
		rows[i] = equipment.PPRow{
			Login: fmt.Sprintf("cliente.%05d@provedor", i), Address: fmt.Sprintf("100.64.%d.%d", (i/250)%250, (i%250)+1),
			Caller: fmt.Sprintf("02:00:00:%02X:%02X:%02X", (i>>16)&0xff, (i>>8)&0xff, i&0xff),
			State:  "ONLINE", Uptime: equipment.PPInterval{Known: true, Min: int64(2 * time.Hour)},
		}
	}
	parts, err := atlassync.BuildSessionsSnapshots(now, atlassync.SourceData{
		ConcentratorSessions: []atlassync.ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc_1", ObservedAt: now.Format(time.RFC3339), Rows: rows,
		}},
	}, SHA256Hex)
	if err != nil || len(parts) != 1 {
		t.Fatalf("BuildSessionsSnapshots: err=%v parts=%d", err, len(parts))
	}
	_ = env.store.PutAtlasSessionsSnapshot(ctx, env.compA, parts)
	rec, _ := env.store.ReadAtlasLink(ctx, env.compA)
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client})
	w.sendNext(ctx, rec, now)
	syncs := env.server.SyncsFor(st.KeyID)
	if len(syncs) != 1 || syncs[0].Payload.SessionsSnapshot == nil || len(syncs[0].Payload.SessionsSnapshot.Items) != 5000 {
		t.Fatalf("expected 5000 sessions delivered, got %d syncs", len(syncs))
	}
	if syncs[0].GzipBytes >= atlassync.MaxBodyGzipBytes || syncs[0].OpenBytes >= atlassync.MaxBodyOpenBytes {
		t.Fatalf("5000 sessions exceeded contract limits: open=%d gzip=%d", syncs[0].OpenBytes, syncs[0].GzipBytes)
	}
	t.Logf("MEASURED_5000_SESSIONS open_bytes=%d gzip_bytes=%d", syncs[0].OpenBytes, syncs[0].GzipBytes)
}

func waitForSessionChange(
	t *testing.T, srv *atlasserver.Server, keyID, login string,
) (atlassync.SessionChange, atlasserver.RecordedSync) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, rec := range srv.SyncsFor(keyID) {
			for _, ch := range rec.Payload.SessionChanges {
				if ch.Login == login {
					return ch, rec
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for session_change %s for %s", login, keyID)
	return atlassync.SessionChange{}, atlasserver.RecordedSync{}
}

func waitForSyncCount(t *testing.T, srv *atlasserver.Server, keyID string, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if len(srv.SyncsFor(keyID)) >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %d syncs for %s (got %d)", want, keyID, len(srv.SyncsFor(keyID)))
}
