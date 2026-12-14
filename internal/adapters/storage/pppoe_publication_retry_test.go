package storage

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"infradesktop/internal/modules/equipment"
)

func TestPPPoEPublicationRollsBackAndReplaysAfterReopening(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	previous := ppSynthetic(t, j, target, 1, "previous")
	o, attempt := reservePPPublicationForRetry(t, j, target)
	// Fail after an earlier row has been inserted in the same publication.
	_, err := j.st.unit.Exec(`CREATE TRIGGER fail_second_publication_row BEFORE INSERT ON pppoe_rows
 WHEN NEW.ordinal=1 BEGIN SELECT RAISE(ABORT,'synthetic publication interruption'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if code := j.st.FinishPPCollection(ctx, companyX, target, attempt.JobID, attempt, o); code != equipment.Unavailable {
		t.Fatalf("interrupted publication: %s", code)
	}
	assertRetryObservation(t, j.st, target.Device.ID, o.ID, equipment.ObservationMissing)
	assertRetryObservation(t, j.st, target.Device.ID, previous.ID, equipment.OK)
	if o.Count != 0 || len(o.Rows) != 2 {
		t.Fatalf("failed transaction modified the input: count=%d rows=%d", o.Count, len(o.Rows))
	}
	if _, err = j.st.unit.Exec("DROP TRIGGER fail_second_publication_row"); err != nil {
		t.Fatal(err)
	}
	reopenPPPublicationStore(t, j)
	if code := j.st.FinishPPCollection(ctx, companyX, target, attempt.JobID, attempt, o); code != equipment.OK {
		t.Fatalf("retomada: %s", code)
	}
	page, code := j.st.PPPage(ctx, companyX, equipment.PPInput{DeviceID: target.Device.ID, ObservationID: o.ID})
	if code != equipment.OK || len(page.Rows) != 2 {
		t.Fatalf("published page: %s rows=%d", code, len(page.Rows))
	}
	assertPPReplayLeavesRowsUntouched(t, j, target, o, attempt)
}

func reservePPPublicationForRetry(t *testing.T, j *journey, target equipment.PPTarget) (*equipment.PPObservation, equipment.PPAttempt) {
	t.Helper()
	ctx := context.Background()
	job := uuid.NewString()
	in := equipment.PPInput{DeviceID: target.Device.ID, Revision: target.Device.Revision, Operation: uuid.NewString()}
	if _, _, code := j.st.ReservePPCollection(ctx, companyX, in, "retry synthetic", job); code != equipment.OK {
		t.Fatal(code)
	}
	o := &equipment.PPObservation{
		ID: uuid.NewString(), DeviceID: target.Device.ID, Scope: equipment.PPScope,
		Provenance: equipment.PPProvenance{Ended: equipment.PPTime(time.Now())},
		Quality:    equipment.PPQuality{Status: "complete", Terminated: true, MembershipChecked: true},
		Rows:       []equipment.PPRow{{ID: "a", Login: "a"}, {ID: "b", Login: "b"}},
	}
	return o, equipment.PPAttempt{JobID: job, State: "SUCCEEDED", Code: equipment.OK, ObservationID: o.ID}
}

func assertRetryObservation(t *testing.T, s *Store, device, observation string, want equipment.Code) {
	t.Helper()
	if _, code := s.PPObservation(context.Background(), companyX, device, observation); code != want {
		t.Fatalf("observation %s: got %s, want %s", observation, code, want)
	}
}

func reopenPPPublicationStore(t *testing.T, j *journey) {
	t.Helper()
	dir := j.st.dir
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	j.st = store
}

func assertPPReplayLeavesRowsUntouched(t *testing.T, j *journey, target equipment.PPTarget,
	o *equipment.PPObservation, attempt equipment.PPAttempt,
) {
	t.Helper()
	reopenPPPublicationStore(t, j)
	for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
		stmt := "CREATE TRIGGER guard_replay_" + op + " BEFORE " + op + " ON pppoe_rows" +
			" BEGIN SELECT RAISE(ABORT,'replay rewrote a published row'); END"
		if _, err := j.st.unit.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if code := j.st.FinishPPCollection(ctx, companyX, target, attempt.JobID, attempt, o); code != equipment.OK {
		t.Fatalf("replay: %s", code)
	}
	page, code := j.st.PPPage(ctx, companyX, equipment.PPInput{DeviceID: target.Device.ID, ObservationID: o.ID})
	if code != equipment.OK || len(page.Rows) != 2 || page.Rows[1].ID != "b" {
		t.Fatalf("replay page: %s %+v", code, page.Rows)
	}
}
