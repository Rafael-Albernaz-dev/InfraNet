package storage

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
)

func TestImportPersistsFiveHundredWithinBudget(t *testing.T) {
	t.Parallel()
	j, s := importFixture(t)
	q := equipmentScope(j)
	q.Op, q.Operation = "inventory.import-confirm", uuid.NewString()
	q.Import = &equipment.ImportInput{}
	for i := 0; i < 500; i++ {
		address := fmt.Sprintf("192.0.2.%d", i)
		if i >= 250 {
			address = fmt.Sprintf("198.51.100.%d", i-250)
		}
		row := equipment.ImportRow{
			Line: i + 1, Name: fmt.Sprintf("Router %d", i),
			Address: address, Port: "22", Role: "AP",
		}
		q.Import.Rows = append(q.Import.Rows, row)
	}
	started := time.Now()
	initial, code := s.Handle(context.Background(), q)
	if code != equipment.OK || initial.OperationState != "RUNNING" {
		t.Fatal(code, initial.OperationState)
	}
	elapsed := time.Since(started)
	t.Logf("500 registros: %s; orçamento: %s", elapsed, equipment.PPPersistenceBudget)
	if elapsed >= equipment.PPPersistenceBudget {
		t.Fatal("queue admission budget", elapsed)
	}
	s.WG.Wait()
	q.Op = "inventory.import-status"
	got := importCall(t, s, q, equipment.OK)
	if got.ImportReceipt == nil || got.ImportReceipt.Created != 500 {
		t.Fatal("queue result", got.ImportReceipt)
	}
	state, code := j.st.ReadEquipment(context.Background(), companyX)
	if code != equipment.OK || len(state.Devices) != 500 {
		t.Fatal(code, len(state.Devices))
	}
}

func TestEquipmentInspectNonblockingAndRealTotalDeadline(t *testing.T) {
	t.Parallel()
	j := newJourneyWithCompany(t)
	s := newEquipment(t, j)
	peer, e := sshfixture.Start(sshfixture.Config{Mode: "handshake"})
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	_, d := setupEquipment(t, j, s, peer.Port())
	q := equipmentScope(j)
	q.Op, q.ID, q.Revision, q.Operation = "trust.inspect", d.ID, 1, uuid.NewString()
	began := time.Now()
	v := equipmentCall(t, s, q, equipment.OK)
	if time.Since(began) > time.Second {
		t.Fatal("inspect blocked the caller")
	}
	snapshot := j.q
	snapshot.Op = "access.snapshot"
	j.call(snapshot, access.OK)
	// The actual 20s budget is exercised once per run without changing production limits.
	until := time.Now().Add(equipment.QueryBudget + 2*time.Second)
	q.Op, q.JobID = "device.query-status", v.Job.ID
	for time.Now().Before(until) {
		r := equipmentCall(t, s, q, equipment.OK)
		if r.Job.State != "RUNNING" {
			if r.Job.Code != equipment.Code(foundation.Deadline) {
				t.Fatal("wrong terminal deadline", r.Job.Code)
			}
			elapsed := time.Since(began)
			if elapsed < equipment.QueryBudget || elapsed > equipment.QueryBudget+time.Second {
				t.Fatal("unbounded total deadline", elapsed)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("job exceeded total deadline")
}

func TestOperationalPersistenceFailureKeepsPreviousReading(t *testing.T) {
	t.Parallel()
	j := newJourneyWithCompany(t)
	s := newEquipment(t, j)
	peer, e := sshfixture.Start(sshfixture.Config{})
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	_, d := setupEquipment(t, j, s, peer.Port())
	q := trustEquipment(t, s, equipmentScope(j), d)
	first := equipmentCall(t, s, q, equipment.OK)
	job := awaitJob(t, s, q, first.Job.ID)
	if job.Result == nil {
		t.Fatal("missing initial reading")
	}
	trig := "CREATE TRIGGER deny_observation BEFORE UPDATE OF observation ON devices " +
		"WHEN NEW.observation IS NOT OLD.observation BEGIN SELECT RAISE(ABORT,'isolated failure'); END"
	if _, e := j.st.unit.Exec(trig); e != nil {
		t.Fatal(e)
	}
	q.Operation = uuid.NewString()
	second := equipmentCall(t, s, q, equipment.OK)
	failed := awaitJob(t, s, q, second.Job.ID)
	if failed.Code != "PERSISTENCE_FAILED" || failed.Result != nil {
		t.Fatal("failed storage reported remote success", failed.Code)
	}
	get := equipmentScope(j)
	get.Op, get.ID = "inventory.get", d.ID
	saved := equipmentCall(t, s, get, equipment.OK).Device
	if !reflect.DeepEqual(saved.Result, job.Result) || saved.LastAttempt.State != "STARTED" || peer.Auth.Load() != 2 {
		t.Fatal("failed storage lost prior data or automatically retried")
	}
}

func TestEnlaceFillsOnlyTheRemainingInventoryCapacity(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 20)
	if c := f.j.st.UpdateEquipment(context.Background(), companyX, func(st *equipment.State) equipment.Code {
		for len(st.Devices) < 4990 {
			n := len(st.Devices)
			st.Devices = append(st.Devices, equipment.Device{
				ID: uuid.NewString(), Name: fmt.Sprint(n), Address: "192.0.2.200",
				Port: 22, Role: equipment.RoleAP, Transport: equipment.TransportSSH, Revision: 1,
			})
		}
		return equipment.OK
	}); c != equipment.OK {
		t.Fatal(c)
	}
	f.round()
	if len(f.devices(t)) != 5000 || f.remote.calls.Load() != 10 {
		t.Fatal("capacity not enforced per client", len(f.devices(t)), f.remote.calls.Load())
	}
	failed := 0
	for _, row := range f.observation.Rows {
		q := equipmentScope(f.j)
		q.Op = "radio.enlace"
		v, c := f.service.HandleRadio(context.Background(), q, equipment.RadioInput{
			DeviceID: f.target.Device.ID, ObservationID: f.observation.ID, RowID: row.ID,
		})
		if c != equipment.OK || v.Enlace == nil {
			t.Fatal(c)
		}
		if v.Enlace.Reason == string(equipment.Limit) {
			failed++
		}
	}
	if failed != 10 {
		t.Fatal("capacity failure did not stay local to remaining clients", failed)
	}
	assertFullEnlaceInventory(t, f)
}
