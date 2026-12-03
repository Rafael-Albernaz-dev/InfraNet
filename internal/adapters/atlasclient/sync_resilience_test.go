package atlasclient

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/atlasserver"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func openCompanyDBForTest(t *testing.T, env *testEnv) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(env.dir, "companies", env.compA+".db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() }) // ignored: test cleanup.
	return db
}

func TestWorkerRestartDoesNotResendAckedEventsAndSendsNewEvents(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	env.server.AddInvite("atlasci_wm_secret", "Provedor Watermark")
	ctx := context.Background()
	st, code := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_wm_secret")
	if code != equipment.OK {
		t.Fatal(code)
	}
	db := openCompanyDBForTest(t, env)
	seedCompanyEvent(t, db, "d_1", "reboot", "2026-12-02T14:55:00Z")

	w1 := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock,
	})
	w1.Step(ctx)
	syncs := env.server.SyncsFor(st.KeyID)
	if len(syncs) != 1 || len(syncs[0].Payload.Events) != 1 {
		t.Fatalf("expected 1 event on first sync, got %+v", syncs)
	}

	// Simulate restart: brand-new Worker over the same Store.
	now = now.Add(10 * time.Second)
	w2 := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock,
	})
	w2.Step(ctx)
	syncs = env.server.SyncsFor(st.KeyID)
	if len(syncs) != 2 || len(syncs[1].Payload.Events) != 0 {
		t.Fatalf("expected 0 old events after restart, got %+v", syncs[1].Payload.Events)
	}

	// New event after restart must still be sent.
	seedCompanyEvent(t, db, "d_1", "reboot", "2026-12-02T15:00:05Z")
	now = now.Add(10 * time.Second)
	w2.Step(ctx)
	syncs = env.server.SyncsFor(st.KeyID)
	if len(syncs) != 3 || len(syncs[2].Payload.Events) != 1 {
		t.Fatalf("expected 1 new event after restart, got %+v", syncs[2].Payload.Events)
	}
}

func TestEventWatermarkIncludesEventsAtSameSecond(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	env.server.AddInvite("atlasci_same_sec", "Provedor SameSec")
	ctx := context.Background()
	st, code := env.svc.LinkAs(ctx, env.compA, env.server.URL(), "atlasci_same_sec", "admin-01")
	if code != equipment.OK || st.LinkedBy != "admin-01" || st.LinkedAt == "" {
		t.Fatalf("LinkAs failed: %+v (%s)", st, code)
	}
	db := openCompanyDBForTest(t, env)
	seedCompanyEvent(t, db, "d_1", "reboot", "2026-12-02T14:59:00Z")

	hist := NewCallHistory()
	env.svc.History = hist
	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, History: hist, Now: clock,
	})
	w.Step(ctx)
	if len(env.server.SyncsFor(st.KeyID)) != 1 || len(env.server.SyncsFor(st.KeyID)[0].Payload.Events) != 1 {
		t.Fatalf("expected first event sent")
	}

	// Second distinct event arriving in the exact same second must not be skipped.
	seedCompanyEvent(t, db, "d_2", "reboot", "2026-12-02T14:59:00Z")
	now = now.Add(10 * time.Second)
	w.Step(ctx)
	syncs := env.server.SyncsFor(st.KeyID)
	if len(syncs) != 2 || len(syncs[1].Payload.Events) != 1 || syncs[1].Payload.Events[0].DeviceID != "d_2" {
		t.Fatalf("expected second event at same second to be sent, got %+v", syncs[1].Payload.Events)
	}
	status, code := env.svc.Status(ctx, env.compA)
	if code != equipment.OK || len(status.RecentCalls) != 2 || status.NextAttemptAt == "" || status.StateSince == "" {
		t.Fatalf("expected status with 2 recent calls and timestamps, got %+v (%s)", status, code)
	}
}

func seedCompanyEvent(t *testing.T, db *sql.DB, devID, kind, at string) {
	t.Helper()
	// ignored: only SQL error is needed to seed test event.
	if _, err := db.Exec(
		`INSERT OR IGNORE INTO devices(id,name,address,port,transport,credential_id,revision,active,
		 fingerprint,trust_origin,role,group_id,trashed_at) VALUES(?,'Conc','192.0.2.1',22,'ssh','',1,1,'','','concentrator','','')`,
		devID,
	); err != nil {
		t.Fatal(err)
	}
	// ignored: only SQL error is needed to seed test event.
	if _, err := db.Exec(
		`INSERT INTO device_equipment_events(device_id,kind,name,stamp,at,row_json) VALUES(?,?,?,?,?,'{}')`,
		devID, kind, "Conc", at, at,
	); err != nil {
		t.Fatal(err)
	}
}

func TestBacklogDrainsInCappedBatchesWithoutLossOrDuplicates(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	env.server.AddInvite("atlasci_cap_secret", "Provedor Cap")
	ctx := context.Background()
	st, code := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_cap_secret")
	if code != equipment.OK {
		t.Fatal(code)
	}
	env.server.SetOverride(st.KeyID, &atlasserver.KeyOverride{Status: http.StatusServiceUnavailable, ErrorCode: "DOWN"})
	seedBacklogItems(t, ctx, env, now, 12000, 8000)

	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock,
	})
	w.Step(ctx) // fails with 503

	env.server.SetOverride(st.KeyID, nil)
	for calls := 0; calls < 10; calls++ {
		wait, _ := w.Step(ctx)
		if wait > 0 {
			break
		}
	}
	verifyBacklogDrain(t, env.server.SyncsFor(st.KeyID), 12000, 8000)
}

func seedBacklogItems(t *testing.T, ctx context.Context, env *testEnv, now time.Time, nChanges, nEvents int) {
	t.Helper()
	changes := make([]atlassync.SessionChange, nChanges)
	reason := "peer not responding"
	for i := range changes {
		ts := now.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339Nano)
		changes[i] = atlassync.SessionChange{
			ChangeID: fmt.Sprintf("ch_%06d", i), Login: fmt.Sprintf("cli.%05d", i),
			ConcentratorID: "dev_1", Change: atlassync.SessionChangeDown,
			At: ts, Reason: &reason, ObservedAt: ts,
		}
	}
	if code := env.store.AddAtlasSessionChanges(ctx, env.compA, changes); code != equipment.OK {
		t.Fatal(code)
	}
	events := make([]atlassync.EventItem, nEvents)
	for i := range events {
		ts := now.Add(time.Duration(i) * time.Millisecond).Format(time.RFC3339Nano)
		events[i] = atlassync.EventItem{
			EventID: fmt.Sprintf("ev_%06d", i), DeviceID: "dev_1",
			Kind: atlassync.EventPPPSession, Subject: fmt.Sprintf("cli.%05d", i),
			StartedAt: ts, Reason: reason,
		}
	}
	if code := env.store.AddAtlasEvents(ctx, env.compA, events); code != equipment.OK {
		t.Fatal(code)
	}
}

func verifyBacklogDrain(t *testing.T, syncs []atlasserver.RecordedSync, wantChanges, wantEvents int) {
	t.Helper()
	if len(syncs) < 3 {
		t.Fatalf("expected >= 3 calls to drain backlog, got %d", len(syncs))
	}
	seenCh := make(map[string]bool, wantChanges)
	seenEv := make(map[string]bool, wantEvents)
	var prevSeq uint64
	maxGzip := 0
	for i, rec := range syncs {
		p := rec.Payload
		if p.Sequence <= prevSeq {
			t.Fatalf("non-increasing sequence at call %d: prev=%d curr=%d", i, prevSeq, p.Sequence)
		}
		prevSeq = p.Sequence
		if len(p.SessionChanges) > storage.MaxSessionChangesPerCall || len(p.Events) > storage.MaxEventsPerCall {
			t.Fatalf("call %d exceeded section cap: changes=%d events=%d", i, len(p.SessionChanges), len(p.Events))
		}
		if rec.GzipBytes >= atlassync.MaxBodyGzipBytes {
			t.Fatalf("call %d exceeded 2 MiB gzip: %d", i, rec.GzipBytes)
		}
		if rec.GzipBytes > maxGzip {
			maxGzip = rec.GzipBytes
		}
		for _, ch := range p.SessionChanges {
			if seenCh[ch.ChangeID] {
				t.Fatalf("duplicate change_id %s", ch.ChangeID)
			}
			seenCh[ch.ChangeID] = true
		}
		for _, ev := range p.Events {
			if seenEv[ev.EventID] {
				t.Fatalf("duplicate event_id %s", ev.EventID)
			}
			seenEv[ev.EventID] = true
		}
	}
	if len(seenCh) != wantChanges || len(seenEv) != wantEvents {
		t.Fatalf("drain mismatch: changes=%d/%d events=%d/%d", len(seenCh), wantChanges, len(seenEv), wantEvents)
	}
	t.Logf("MEASURED_BACKLOG_DRAIN calls=%d max_gzip_bytes=%d", len(syncs), maxGzip)
}

func TestStepCostWithFiveThousandSessionsAndThreeHundredDevices(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	env.server.AddInvite("atlasci_perf_secret", "Provedor Perf")
	ctx := context.Background()
	if _, code := env.svc.Link(ctx, env.compA, env.server.URL(), "atlasci_perf_secret"); code != equipment.OK {
		t.Fatal(code)
	}
	seedScaleCompanyDB(t, openCompanyDBForTest(t, env), env.compA, now, 300, 5000)

	w := NewWorker(WorkerConfig{
		Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock,
	})
	// Initial step sends initial snapshot + inventory.
	w.Step(ctx)

	// Measure steady-state pulse steps (10s ticks, nothing changed).
	var total time.Duration
	const rounds = 5
	for i := 0; i < rounds; i++ {
		now = now.Add(10 * time.Second)
		start := time.Now()
		w.Step(ctx)
		total += time.Since(start)
	}
	avg := total / rounds
	t.Logf("MEASURED_STEP_COST_AVG=%v (rounds=%d)", avg, rounds)
}

func seedScaleCompanyDB(t *testing.T, db *sql.DB, company string, now time.Time, nDevices, nSessions int) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const nConcs = 3
	for i := 0; i < nDevices; i++ {
		role := string(equipment.RoleAP)
		if i < nConcs {
			role = string(equipment.RoleConcentrator)
		}
		id := fmt.Sprintf("dev_%03d", i)
		// ignored: only SQL error is needed to seed devices.
		if _, err = tx.Exec(
			`INSERT INTO devices(id,name,address,port,transport,credential_id,revision,active,
			 fingerprint,trust_origin,role,group_id,trashed_at) VALUES(?,?,?,22,'ssh','',1,1,'','','`+role+`','','')`,
			id, fmt.Sprintf("Equip-%03d", i), fmt.Sprintf("192.0.2.%d", (i%250)+1),
		); err != nil {
			t.Fatal(err)
		}
	}
	seedScaleConcentratorSessions(t, tx, company, now, nConcs, nSessions)
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func seedScaleConcentratorSessions(t *testing.T, tx *sql.Tx, company string, now time.Time, nConcs, total int) {
	t.Helper()
	stmt, err := tx.Prepare(`INSERT INTO pppoe_rows(observation_id,row_id,ordinal,login,address,caller_id,
		search_text,uptime_ns,row_json,row_bytes) VALUES(?,?,?,?,?,?,?,?,?,100)`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	rem := total
	for c := 0; c < nConcs && rem > 0; c++ {
		count := min(2000, rem)
		rem -= count
		devID := fmt.Sprintf("dev_%03d", c)
		obsID := fmt.Sprintf("obs_scale_%d", c)
		obsMeta, _ := json.Marshal(equipment.PPObservation{
			ID: obsID, DeviceID: devID, Scope: equipment.PPScope,
			Provenance: equipment.PPProvenance{
				Company: company, DeviceID: devID, Started: now.Format(time.RFC3339), Ended: now.Format(time.RFC3339),
			},
			Online: count, Count: count,
		})
		// ignored: only SQL error is needed to seed observation.
		if _, err = tx.Exec(
			`INSERT INTO pppoe_observations(id,device_id,scope,meta_json,meta_bytes,row_count,payload_bytes)
			 VALUES(?,?,'pppoe-active-v1',?,?,?,?)`,
			obsID, devID, string(obsMeta), len(obsMeta), count, count*120,
		); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < count; i++ {
			idx := c*2000 + i
			login := fmt.Sprintf("cliente.%05d", idx)
			addr := fmt.Sprintf("100.64.%d.%d", (idx/250)%250, (idx%250)+1)
			caller := fmt.Sprintf("02:00:00:%02X:%02X:%02X", (idx>>16)&0xff, (idx>>8)&0xff, idx&0xff)
			rowJSON := fmt.Sprintf(`{"row_id":"r%d","login":"%s","address":"%s","caller_id":"%s","state":"ONLINE"}`, idx, login, addr, caller)
			// ignored: only SQL error is needed to seed PPP rows.
			if _, err = stmt.Exec(obsID, fmt.Sprintf("r%d", idx), i, login, addr, caller, login, 3600000000000, rowJSON); err != nil {
				t.Fatal(err)
			}
		}
		// ignored: only SQL error is needed to point pppoe_current.
		if _, err = tx.Exec(`INSERT INTO pppoe_current(device_id,scope,observation_id) VALUES(?,'pppoe-active-v1',?)`, devID, obsID); err != nil {
			t.Fatal(err)
		}
	}
}
