package storage

import (
	"context"
	"github.com/google/uuid"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestOperationalEditsPreserveOnlyMatchingReading(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"name-active", "name-inactive", "name-pending", "address", "port", "credential"} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()
			newMetadataFixture(t, change).editAndVerify()
		})
	}
}

func assertOperationalExplicitRecovery(
	t *testing.T, j *journey, s *equipment.Service, q equipment.Command, saved *equipment.Device,
) {
	t.Helper()
	reset := equipmentScope(j)
	reset.Op, reset.ID, reset.Revision, reset.Operation = "trust.reset", saved.ID, saved.Revision, uuid.NewString()
	resetView := equipmentCall(t, s, reset, equipment.OK)
	equipmentCall(t, s, reset, equipment.OK)
	if resetView.Device.Fingerprint != "" || resetView.Device.TrustAcceptance != nil ||
		!reflect.DeepEqual(resetView.Device.Result, saved.Result) {
		t.Fatal("explicit recovery erased reading or kept pin")
	}
	q.Revision, q.Operation = resetView.Device.Revision, uuid.NewString()
	equipmentCall(t, s, q, equipment.TrustRequired)
	state, c := j.st.ReadEquipment(context.Background(), companyX)
	if c != equipment.OK || len(state.Devices) != 1 {
		t.Fatal("recovery storage")
	}
}

func assertOperationalFailureAndRecovery(
	t *testing.T, j *journey, s *equipment.Service, q equipment.Command, peer *sshfixture.Server, second equipment.Job,
) {
	t.Helper()
	get := equipmentScope(j)
	get.Op, get.ID = "inventory.get", q.ID
	saved := equipmentCall(t, s, get, equipment.OK).Device
	if saved.LastAttempt == nil || saved.LastAttempt.State != "SUCCEEDED" || saved.Result.Quality != "partial" {
		t.Fatal("missing partial attempt")
	}
	peer.Close()
	q.Operation = uuid.NewString()
	failed := awaitJob(t, s, q, equipmentCall(t, s, q, equipment.OK).Job.ID)
	if failed.Code != equipment.RadioCodeConnectFailed {
		t.Fatal(failed.Code)
	}
	saved = equipmentCall(t, s, get, equipment.OK).Device
	if saved.LastAttempt.State != "FAILED" ||
		saved.LastAttempt.Code != equipment.RadioCodeConnectFailed ||
		!reflect.DeepEqual(saved.Result, second.Result) {
		t.Fatal("failed retry lost last valid result or recent attempt")
	}
	assertOperationalExplicitRecovery(t, j, s, q, saved)
}

func TestOperationalPartsFailureAttemptAndExplicitRecovery(t *testing.T) {
	t.Parallel()
	j := newJourneyWithCompany(t)
	s := newEquipment(t, j)
	var mode atomic.Value
	mode.Store("")
	peer, e := sshfixture.Start(sshfixture.Config{InterfaceMode: func() string { return mode.Load().(string) }})
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	_, d := setupEquipment(t, j, s, peer.Port())
	q := trustEquipment(t, s, equipmentScope(j), d)
	run := func() equipment.Job {
		q.Operation = uuid.NewString()
		return awaitJob(t, s, q, equipmentCall(t, s, q, equipment.OK).Job.ID)
	}
	first := run()
	if first.Code != equipment.OK {
		t.Fatal(first.Code)
	}
	mode.Store("interfaces-permission")
	second := run()
	if second.Code != equipment.OK || second.Result == nil ||
		second.Result.InterfacePart.Status != "stale" ||
		second.Result.InterfacePart.Code != equipment.RadioCodeRemotePermissionDenied ||
		second.Result.InterfacePart.At != first.Result.InterfacePart.At ||
		!reflect.DeepEqual(second.Result.Interfaces, first.Result.Interfaces) ||
		second.Result.At == first.Result.At {
		t.Fatal("did not preserve separately dated interface snapshot")
	}
	assertOperationalFailureAndRecovery(t, j, s, q, peer, second)
}

func TestOperationalAcceptanceRejectsWrongCandidateAndScope(t *testing.T) {
	t.Parallel()
	j := newJourneyWithCompany(t)
	j.create(companyY, "Y", access.OK)
	s := newEquipment(t, j)
	peer, e := sshfixture.Start(sshfixture.Config{})
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	_, d := setupEquipment(t, j, s, peer.Port())
	_, other := setupEquipment(t, j, s, peer.Port())
	inspect := equipmentScope(j)
	inspect.Op = "trust.inspect"
	inspect.ID = d.ID
	inspect.Revision = 1
	inspect.Operation = uuid.NewString()
	v := equipmentCall(t, s, inspect, equipment.OK)
	job := awaitJob(t, s, inspect, v.Job.ID)
	accept := inspect
	accept.Op = "trust.confirm"
	accept.JobID = job.ID
	accept.Fingerprint = job.Fingerprint
	accept.Operation = uuid.NewString()
	for _, change := range []string{"device", "revision", "key", "job"} {
		bad := accept
		bad.Operation = uuid.NewString()
		switch change {
		case "device":
			bad.ID = other.ID
		case "revision":
			bad.Revision++
		case "key":
			bad.Fingerprint = "SHA256:other"
		case "job":
			bad.JobID = uuid.NewString()
		}
		equipmentCall(t, s, bad, equipment.TrustRequired)
	}
	// Completed inspection cancellation is a UI dismissal; it cannot accept another device.
	j.selectCompany(companyY, access.OK)
	equipmentCall(t, s, accept, equipment.Changed)
	if peer.Auth.Load() != 0 {
		t.Fatal("negative acceptance sent password")
	}
}

func prepareOperationalLegacyV3Device(t *testing.T, j *journey, conflict bool) {
	t.Helper()
	s := newEquipment(t, j)
	_, d := setupEquipment(t, j, s, 22)
	legacy := `{"identity":"Previous router","version":"6.49","interfaces":[],"observed_at":"2026-10-23T10:00:00Z"}`
	q := "UPDATE devices SET fingerprint=?,trust_origin=?,observation=? WHERE id=?"
	if _, e := j.st.unit.Exec(q, "SHA256:legacy", "Historical independent source", legacy, d.ID); e != nil {
		t.Fatal(e)
	}
	dropPPPoEFixtureSchema(t, j)
	dropV4 := "ALTER TABLE devices DROP COLUMN trust_acceptance;DELETE FROM schema_migrations WHERE version=4"
	if _, e := j.st.unit.Exec(dropV4); e != nil {
		t.Fatal(e)
	}
	if !conflict {
		if _, e := j.st.unit.Exec("ALTER TABLE devices DROP COLUMN last_attempt"); e != nil {
			t.Fatal(e)
		}
	}
}

func runOperationalAdditiveV3Case(t *testing.T, conflict bool) {
	t.Helper()
	j := newJourneyWithCompany(t)
	prepareOperationalLegacyV3Device(t, j, conflict)
	e := j.st.validateUnit(j.st.unit, companyX)
	if conflict {
		if e == nil {
			t.Fatal("conflict accepted")
		}
		var columns int
		j.st.unit.QueryRow("SELECT count(*) FROM pragma_table_info('devices') WHERE name='trust_acceptance'").Scan(&columns)
		if columns != 0 {
			t.Fatal("failed V4 migration left first column")
		}
		return
	}
	if e != nil {
		t.Fatal(e)
	}
	state, code := j.st.ReadEquipment(context.Background(), companyX)
	if code != equipment.OK || state.Devices[0].TrustAcceptance != nil ||
		state.Devices[0].TrustOrigin != "Historical independent source" ||
		state.Devices[0].Fingerprint != "SHA256:legacy" ||
		state.Devices[0].Result.Identity != "Previous router" ||
		len(state.Credentials) != 1 || len(state.WrappedKey) == 0 {
		t.Fatal("upgrade reclassified or lost legacy data")
	}
	var h string
	j.st.unit.QueryRow("SELECT checksum FROM schema_migrations WHERE version=3").Scan(&h)
	if h != checksum([]byte(companyEquipmentSchema)) {
		t.Fatal("changed historical checksum")
	}
}

func TestOperationalAdditiveV3MigrationPreservesLegacy(t *testing.T) {
	t.Parallel()
	for _, conflict := range []bool{false, true} {
		t.Run(map[bool]string{false: "upgrade", true: "rollback"}[conflict], func(t *testing.T) {
			t.Parallel()
			runOperationalAdditiveV3Case(t, conflict)
		})
	}
}

func assertMetadataRevision(t *testing.T, saved, before equipment.Device, change string) {
	t.Helper()
	expected := before.Revision + 1
	if saved.Revision != expected || saved.Active != before.Active {
		t.Fatal("metadata changed activity/revision", saved.Revision, expected)
	}
}
