package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

func TestLimitedCatalogUpdatesProfilesAndDefersRemovalUntilComplete(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	aceiteCartSave(t, j, target, 0, false, "ana", "bia")
	missingAt := equipment.PPTime(aceiteCartT0.Add(time.Minute))
	result := &equipment.PPReadResult{
		Scope: equipment.PPPCatalogScope, Ended: missingAt, CatalogLimited: true,
		Rows: []equipment.PPReadRow{
			{Kind: "secret", Entry: &equipment.PPPEntry{Kind: "secret", Name: "ana"}},
			{Kind: "profile", Entry: &equipment.PPPEntry{Kind: "profile", Name: "perfil-novo"}},
		},
	}
	if code := j.st.SavePPPCatalog(ctx, companyX, target.Device, target.Credential.Metadata.Revision, result); code != equipment.OK {
		t.Fatal(code)
	}
	assertLimitedCatalogProfile(t, j, target.Device.ID)
	if wallet := aceiteCartWallet(t, j, target); len(wallet) != 2 || !wallet["ana"] || !wallet["bia"] {
		t.Fatalf("carteira após leitura limitada = %v; esperava ana e bia", wallet)
	}
	if removed := aceiteCartRemoved(t, j, target); len(removed) != 0 {
		t.Fatalf("primeira leitura limitada confirmou %d remoções", len(removed))
	}

	aceiteCartSave(t, j, target, 6, true, "ana")
	if removed := aceiteCartRemoved(t, j, target); len(removed) != 0 {
		t.Fatalf("segunda leitura limitada confirmou %d remoções", len(removed))
	}
	aceiteCartSave(t, j, target, 9, false, "ana")
	removed := aceiteCartRemoved(t, j, target)
	if len(removed) != 1 || removed[0].Name != "bia" || removed[0].At != missingAt {
		t.Fatalf("esperava remoção de bia desde %s; veio %+v", missingAt, removed)
	}
	aceiteCartSave(t, j, target, 10, false, "ana", "bia")
	if removed = aceiteCartRemoved(t, j, target); len(removed) != 0 || !aceiteCartWallet(t, j, target)["bia"] {
		t.Fatal("bia retornou no catálogo, mas a remoção ou a carteira não refletiu a volta")
	}
}

func assertLimitedCatalogProfile(t *testing.T, j *journey, device string) {
	t.Helper()
	catalog, _, limited, code := j.st.ReadPPPCatalog(context.Background(), companyX, device)
	if code != equipment.OK || !limited {
		t.Fatalf("leitura limitada não gravada: code=%v limited=%v", code, limited)
	}
	for _, entry := range catalog {
		if entry.Kind == "profile" && entry.Name == "perfil-novo" {
			return
		}
	}
	t.Fatal("perfil novo ausente no catálogo limitado")
}

func TestPPPSecretRemovalsRetentionDeletesOnlyExpiredConfirmedRows(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	expired := equipment.PPTime(now.Add(-366 * 24 * time.Hour))
	recent := equipment.PPTime(now.Add(-364 * 24 * time.Hour))
	code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		// ignored: Only the SQL error is needed for this synthetic retention fixture.
		if _, err := tx.Exec(`INSERT INTO ppp_secret_removals VALUES(?,'expired','{"kind":"secret","name":"expired"}',?,?)`,
			target.Device.ID, expired, expired); err != nil {
			t.Fatal(err)
		}
		// ignored: Only the SQL error is needed for this synthetic retention fixture.
		if _, err := tx.Exec(`INSERT INTO ppp_secret_removals VALUES(?,'recent','{"kind":"secret","name":"recent"}',?,?)`,
			target.Device.ID, recent, recent); err != nil {
			t.Fatal(err)
		}
		// ignored: Only the SQL error is needed for this synthetic retention fixture.
		if _, err := tx.Exec(`INSERT INTO ppp_secret_removals VALUES(?,'pending','{"kind":"secret","name":"pending"}',?,NULL)`,
			target.Device.ID, expired); err != nil {
			t.Fatal(err)
		}
		if err := pulseHistoryGC(ctx, tx, now); err != nil {
			t.Fatal(err)
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
	removed, code := j.st.ReadPPPRemovals(ctx, companyX, "")
	if code != equipment.OK || len(removed) != 1 || removed[0].Name != "recent" {
		t.Fatalf("expected only recent confirmed removal after GC, got %v %+v", code, removed)
	}
	var total int
	if err := j.st.unit.QueryRow("SELECT count(*) FROM ppp_secret_removals").Scan(&total); err != nil || total != 2 {
		t.Fatalf("expected recent + pending rows preserved, got total=%d err=%v", total, err)
	}
}

func TestPersistPPCollectionRetainsWalletOfflinePastTwentyFourHours(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	t0 := time.Now().UTC().Add(-31 * 24 * time.Hour).Truncate(time.Second)
	aceiteCartSave(t, j, target, 0, false, "ana")
	first := ppObsAt(target, "obs-1", t0,
		equipment.PPRow{ID: "r1", RemoteID: "*1", SessionID: "s1", Login: "ana", Address: "198.51.100.1",
			Caller: "02:00:5E:00:00:01", Uptime: equipment.PPInterval{Min: 60, Max: 61, Known: true}},
		equipment.PPRow{ID: "r2", RemoteID: "*2", SessionID: "s2", Login: "radius-only", Address: "198.51.100.2",
			Caller: "02:00:5E:00:00:02", Uptime: equipment.PPInterval{Min: 60, Max: 61, Known: true}},
	)
	savePPRound(t, j, target, first)
	second := ppObsAt(target, "obs-2", t0.Add(time.Minute))
	savePPRound(t, j, target, second)
	later := ppObsAt(target, "obs-3", t0.Add(30*24*time.Hour))
	savePPRound(t, j, target, later)

	page, code := j.st.PPPage(ctx, companyX, equipment.PPInput{DeviceID: target.Device.ID, ObservationID: "obs-3"})
	if code != equipment.OK || len(page.Rows) != 1 || page.Rows[0].Login != "ana" || page.Rows[0].State != "OFFLINE" {
		t.Fatalf("expected only wallet login ana OFFLINE after 30 days, got %v %+v", code, page.Rows)
	}
}

func ppObsAt(target equipment.PPTarget, id string, at time.Time, rows ...equipment.PPRow) *equipment.PPObservation {
	return &equipment.PPObservation{
		ID: id, DeviceID: target.Device.ID, Scope: equipment.PPScope,
		Provenance: equipment.PPProvenance{
			Projection: "pppoe-v1", Codec: "json-v1", Capabilities: "pppoe-active-v1",
			Installation: target.Installation, Company: target.Company, DeviceID: target.Device.ID,
			Revision: target.Device.Revision, Connection: equipment.PPConnection(target.Device),
			CredentialRevision: target.Credential.Metadata.Revision, Family: "routeros", Version: "7.15",
			Epoch: "e1", Started: equipment.PPTime(at), Ended: equipment.PPTime(at.Add(time.Second)),
			RouterUptime:      equipment.PPInterval{Min: int64(time.Hour), Max: int64(time.Hour), Known: true},
			RouterFinalUptime: equipment.PPInterval{Min: int64(time.Hour + time.Second), Max: int64(time.Hour + time.Second), Known: true},
		},
		Quality: equipment.PPQuality{Status: "complete", Code: equipment.OK, CountsKnown: true,
			Eligible: len(rows), Returned: len(rows), Terminated: true, MembershipChecked: true},
		Rows: rows,
	}
}

func savePPRound(t *testing.T, j *journey, target equipment.PPTarget, obs *equipment.PPObservation) {
	t.Helper()
	ctx := context.Background()
	in := equipment.PPInput{DeviceID: target.Device.ID, Revision: target.Device.Revision, Operation: "op-" + obs.ID}
	job, _, code := j.st.ReservePPCollection(ctx, companyX, in, "e1", "job-"+obs.ID)
	if code != equipment.OK {
		t.Fatal(code)
	}
	attempt := equipment.PPAttempt{Epoch: "e1", JobID: job, State: "SUCCEEDED", Code: equipment.OK,
		At: obs.Provenance.Ended, Quality: obs.Quality, ObservationID: obs.ID}
	if code = j.st.FinishPPCollection(ctx, companyX, target, job, attempt, obs); code != equipment.OK {
		t.Fatal(code)
	}
}
