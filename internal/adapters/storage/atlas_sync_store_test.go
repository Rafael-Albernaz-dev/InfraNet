package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

func TestAtlasSyncStorePersistenceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	j := newJourneyWithCompany(t)
	j.st.collector = true
	company := j.q.Profile
	if _, err := j.st.OpenCollectionCompany(ctx, company); err != nil {
		t.Fatal(err)
	}
	seedAtlasPersistenceData(t, ctx, j.st, company)
	dir := j.st.dir
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenCollector(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if _, err = reopened.OpenCollectionCompany(ctx, company); err != nil {
		t.Fatal(err)
	}
	verifyAtlasPersistenceAfterRestart(t, ctx, reopened, company)
}

func seedAtlasPersistenceData(t *testing.T, ctx context.Context, st *Store, company string) {
	t.Helper()
	rec := atlassync.LinkRecord{
		CollectorID: "col_1", KeyID: "key_1", AccountName: "Provedor Teste",
		Endpoint: "http://127.0.0.1:9999", SealedPrivateKey: []byte("sealed-bytes"), State: "OK",
	}
	if code := st.SaveAtlasLink(ctx, company, rec, nil); code != equipment.OK {
		t.Fatalf("SaveAtlasLink: %s", code)
	}
	for want := uint64(1); want <= 2; want++ {
		if seq, code := st.AdvanceAtlasSequence(ctx, company); code != equipment.OK || seq != want {
			t.Fatalf("AdvanceAtlasSequence: seq=%d want=%d code=%s", seq, want, code)
		}
	}
	snaps := []atlassync.SessionsSnapshot{
		{SnapshotID: "snap_old", ObservedAt: "2026-12-09T11:58:00Z", Part: 1, Parts: 1},
		{SnapshotID: "snap_new", ObservedAt: "2026-12-09T11:59:00Z", Part: 1, Parts: 1},
	}
	for _, s := range snaps {
		if code := st.PutAtlasSessionsSnapshot(ctx, company, []atlassync.SessionsSnapshot{s}); code != equipment.OK {
			t.Fatal(code)
		}
	}
	if code := st.AddAtlasEvents(ctx, company, []atlassync.EventItem{
		{EventID: "ev_old", StartedAt: "2026-12-01T10:00:00Z"},
		{EventID: "ev_keep", StartedAt: "2026-12-08T10:00:00Z"},
		{EventID: "ev_keep", StartedAt: "2026-12-08T10:00:00Z"},
	}); code != equipment.OK {
		t.Fatal(code)
	}
	ch := atlassync.SessionChange{
		ChangeID: "ch_1", Login: "cli.a", ConcentratorID: "dev_1",
		Change: atlassync.SessionChangeDown, At: "2026-12-09T11:55:00Z",
	}
	if code := st.AddAtlasSessionChanges(ctx, company, []atlassync.SessionChange{ch, ch}); code != equipment.OK {
		t.Fatal(code)
	}
}

func verifyAtlasPersistenceAfterRestart(t *testing.T, ctx context.Context, reopened *Store, company string) {
	t.Helper()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	seq3, code := reopened.AdvanceAtlasSequence(ctx, company)
	if code != equipment.OK || seq3 != 3 {
		t.Fatalf("sequence must survive restart: got %d (%s)", seq3, code)
	}
	batch, code := reopened.LoadAtlasOutbox(ctx, company, now)
	if code != equipment.OK {
		t.Fatalf("LoadAtlasOutbox: %s", code)
	}
	if batch.SessionsSnapshotID != "snap_new" || len(batch.Events) != 1 || batch.Events[0].EventID != "ev_keep" {
		t.Fatalf("unexpected snapshots/events after restart: %+v", batch)
	}
	if len(batch.SessionChanges) != 1 {
		t.Fatalf("unexpected session changes after restart: %+v", batch.SessionChanges)
	}
	ack := AtlasOutboxAck{SessionsSnapshotID: "snap_new", EventIDs: []string{"ev_keep"}, ChangeIDs: []string{"ch_1"}}
	if code = reopened.AckAtlasOutbox(ctx, company, ack); code != equipment.OK {
		t.Fatalf("AckAtlasOutbox: %s", code)
	}
	status, code := reopened.AtlasStatus(ctx, company, now)
	if code != equipment.OK || !status.Linked || status.QueueSize != 0 || status.Sequence != 3 {
		t.Fatalf("unexpected status after ack: %+v (%s)", status, code)
	}
}

func TestPersistPPCollectionRecordsDownChangeWithReasonAndSignalsWake(t *testing.T) {
	ctx := context.Background()
	j, target := ppStoreSetup(t)
	st := j.st
	company := companyX
	devID := target.Device.ID
	t1 := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)

	// Unlinked company: 0 session_changes recorded.
	persistObsForTest(t, st, company, ppObsAt(target, "obs-1", t1,
		equipment.PPRow{ID: "r1", RemoteID: "*1", SessionID: "s1", Login: "cli.unlinked", Address: "198.51.100.1", Caller: "02:00:00:00:00:01"},
	))
	persistObsForTest(t, st, company, ppObsAt(target, "obs-2", t1.Add(10*time.Second)))
	batch, code := st.LoadAtlasOutbox(ctx, company, t1.Add(time.Minute))
	if code != equipment.OK || len(batch.SessionChanges) != 0 {
		t.Fatalf("unlinked company must record 0 changes, got %d (%s)", len(batch.SessionChanges), code)
	}

	// Linked company: drop with ppp_log_reasons records DOWN + reason and signals wake.
	link := atlassync.LinkRecord{
		CollectorID: "col_1", KeyID: "key_1", AccountName: "Provedor",
		Endpoint: "http://127.0.0.1:9999", SealedPrivateKey: []byte("sealed"), State: "OK",
	}
	if code = st.SaveAtlasLink(ctx, company, link, nil); code != equipment.OK {
		t.Fatal(code)
	}
	wake := st.AtlasWake(ctx, company)
	drainWake(wake)

	persistObsForTest(t, st, company, ppObsAt(target, "obs-3", t1.Add(20*time.Second),
		equipment.PPRow{ID: "r2", RemoteID: "*2", SessionID: "s2", Login: "cli.drop", Address: "198.51.100.2", Caller: "02:00:00:00:00:02"},
	))
	// Ack the UP change from obs-3 and drain wake so obs-4 isolates the DOWN transition.
	if upBatch, c := st.LoadAtlasOutbox(ctx, company, t1.Add(time.Minute)); c == equipment.OK && len(upBatch.SessionChanges) > 0 {
		ids := make([]string, len(upBatch.SessionChanges))
		for i, ch := range upBatch.SessionChanges {
			ids[i] = ch.ChangeID
		}
		_ = st.AckAtlasOutbox(ctx, company, AtlasOutboxAck{ChangeIDs: ids}) // ignored: test setup cleanup.
	}
	drainWake(wake)
	// ignored: only SQL error is needed to seed ppp_log_reasons.
	if _, err := st.unit.ExecContext(ctx,
		"INSERT INTO ppp_log_reasons(device_id,login,at,reason) VALUES(?,?,?,?)",
		devID, "cli.drop", equipment.PPTime(t1.Add(25*time.Second)), "peer not responding",
	); err != nil {
		t.Fatal(err)
	}
	persistObsForTest(t, st, company, ppObsAt(target, "obs-4", t1.Add(30*time.Second)))

	select {
	case <-wake:
	default:
		t.Fatal("expected AtlasWake channel to be signaled on PPP drop")
	}
	batch, code = st.LoadAtlasOutbox(ctx, company, t1.Add(time.Minute))
	if code != equipment.OK || len(batch.SessionChanges) != 1 {
		t.Fatalf("expected 1 session_change, got %+v (%s)", batch.SessionChanges, code)
	}
	ch := batch.SessionChanges[0]
	if ch.Login != "cli.drop" || ch.Change != atlassync.SessionChangeDown || ch.Reason == nil || *ch.Reason != "peer not responding" {
		t.Fatalf("unexpected session_change: %+v", ch)
	}
}

func TestFinishPPCollectionWakesCompanyUnitInCollectorMode(t *testing.T) {
	ctx := context.Background()
	j, target := ppStoreSetup(t)
	st := j.st
	company := companyX
	st.collector = true
	if _, err := st.OpenCollectionCompany(ctx, company); err != nil {
		t.Fatal(err)
	}
	link := atlassync.LinkRecord{
		CollectorID: "col_w", KeyID: "key_w", AccountName: "Provedor Wake",
		Endpoint: "http://127.0.0.1:9999", SealedPrivateKey: []byte("sealed"), State: "OK",
	}
	if code := st.SaveAtlasLink(ctx, company, link, nil); code != equipment.OK {
		t.Fatal(code)
	}
	t1 := time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	persistObsForTest(t, st, company, ppObsAt(target, "obs-wake-0", t1,
		equipment.PPRow{ID: "rw1", RemoteID: "*1", SessionID: "sw1", Login: "cli.wake", Address: "198.51.100.9", Caller: "02:00:00:00:00:09"},
	))
	wake := st.AtlasWake(ctx, company)
	drainWake(wake)

	job := "job-wake-1"
	in := equipment.PPInput{DeviceID: target.Device.ID, Revision: target.Device.Revision, Operation: "op-wake-1"}
	if _, _, code := st.ReservePPCollection(ctx, company, in, "synthetic", job); code != equipment.OK {
		t.Fatalf("ReservePPCollection: %s", code)
	}
	obs := ppObsAt(target, "obs-wake-1", t1.Add(15*time.Second))
	if code := st.FinishPPCollection(ctx, company, target, job, equipment.PPAttempt{JobID: job}, obs); code != equipment.OK {
		t.Fatalf("FinishPPCollection: %s", code)
	}
	select {
	case <-wake:
	default:
		t.Fatal("expected company unit AtlasWake channel to be signaled by FinishPPCollection")
	}
}

func persistObsForTest(t *testing.T, st *Store, company string, obs *equipment.PPObservation) {
	t.Helper()
	ctx := context.Background()
	code := st.ppWriteUnit(ctx, company, func(unit *Store, tx *sql.Tx) equipment.Code {
		return unit.persistPPCollection(ctx, tx, obs)
	})
	if code != equipment.OK {
		t.Fatalf("persistPPCollection(%s) failed: %s", obs.ID, code)
	}
}

func drainWake(ch <-chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}
