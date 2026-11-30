package storage

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/pulse"
)

func createWorkspaceTestDevice(t *testing.T, j *journey) equipment.Device {
	t.Helper()
	svc := newEquipment(t, j)
	q := equipmentScope(j)
	q.Op, q.ID, q.Operation = "inventory.create", uuid.NewString(), uuid.NewString()
	q.Name, q.Address, q.Port = "AP-01", "192.0.2.20", 22
	q.Transport, q.Role = equipment.TransportSSH, equipment.RoleAP
	dev := equipmentCall(t, svc, q, equipment.OK).Device
	if dev == nil {
		t.Fatal("device not created")
	}
	return *dev
}

func TestWorkspaceDeviceNoteAndMaintenanceEvent(t *testing.T) {
	j := newJourneyWithCompany(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 27, 14, 0, 0, 0, time.UTC)
	dev := createWorkspaceTestDevice(t, j)

	code := j.st.UpdateEquipment(ctx, j.q.Profile, func(st *equipment.State) equipment.Code {
		if c := inventory.SetDeviceNote(st, dev.ID, dev.Revision, "troca planejada"); c != equipment.OK {
			return c
		}
		return inventory.StartMaintenance(st, dev.ID, dev.Revision+1, t0.Add(time.Hour), "manutenção", t0)
	})
	if code != equipment.OK {
		t.Fatalf("update note/maintenance: %v", code)
	}
	st, code := j.st.ReadEquipment(ctx, j.q.Profile)
	if code != equipment.OK {
		t.Fatalf("read: %v", code)
	}
	got := inventory.DeviceByID(&st, dev.ID)
	if got == nil || got.Note != "troca planejada" || got.Maintenance == nil || got.Maintenance.Reason != "manutenção" {
		t.Fatalf("persisted device = %+v", got)
	}
	snap := pulse.Snapshot{
		Devices: map[string]pulse.DeviceStatus{
			dev.ID: {Address: dev.Address, State: pulse.Offline, Since: t0.Add(5 * time.Minute), InMaintenance: true},
		},
	}
	if err := j.st.SavePresence(ctx, j.q.Profile, snap, t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("save presence: %v", err)
	}
	rows, _, code := j.st.ListEvents(ctx, j.q.Profile, equipment.EventQuery{DeviceID: dev.ID})
	if code != equipment.OK || len(rows) != 1 || rows[0].Kind != "OFFLINE" || rows[0].Reason != equipment.EventReasonMaintenance {
		t.Fatalf("maintenance event = %+v (code=%v)", rows, code)
	}
}

func TestWorkspaceTrashPurgeKeepsHistory(t *testing.T) {
	j := newJourneyWithCompany(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 27, 14, 0, 0, 0, time.UTC)
	dev := createWorkspaceTestDevice(t, j)

	snap := pulse.Snapshot{
		Devices: map[string]pulse.DeviceStatus{
			dev.ID: {Address: dev.Address, State: pulse.Offline, Since: t0.Add(time.Minute)},
		},
	}
	if err := j.st.SavePresence(ctx, j.q.Profile, snap, t0.Add(time.Minute)); err != nil {
		t.Fatalf("save presence: %v", err)
	}
	code := j.st.UpdateEquipment(ctx, j.q.Profile, func(st *equipment.State) equipment.Code {
		return inventory.TrashDevice(st, dev.ID, dev.Revision, t0)
	})
	if code != equipment.OK {
		t.Fatalf("trash: %v", code)
	}
	code = j.st.UpdateEquipment(ctx, j.q.Profile, func(st *equipment.State) equipment.Code {
		ids := inventory.PurgeTrash(st, t0.Add(30*24*time.Hour))
		if len(ids) != 1 || ids[0] != dev.ID {
			return equipment.Invalid
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatalf("purge: %v", code)
	}
	after, code := j.st.ReadEquipment(ctx, j.q.Profile)
	if code != equipment.OK || inventory.DeviceByID(&after, dev.ID) != nil {
		t.Fatalf("purged device still present")
	}
	hist, _, code := j.st.ListEvents(ctx, j.q.Profile, equipment.EventQuery{DeviceID: dev.ID})
	if code != equipment.OK || len(hist) != 1 {
		t.Fatalf("history must survive trash purge without cascade: %+v (code=%v)", hist, code)
	}
}

func TestMigrationThirtyAtomicRollbackPreservesTwentyNine(t *testing.T) {
	j := newJourneyWithCompany(t)
	db := j.st.unit
	var version int
	if err := db.QueryRow("SELECT max(version) FROM schema_migrations").Scan(&version); err != nil || version != len(companySchemas()) {
		t.Fatalf("version=%d err=%v, want %d", version, err, len(companySchemas()))
	}
	if _, err := db.Exec("DROP TABLE collector_samples; DELETE FROM schema_migrations WHERE version>=30"); err != nil {
		t.Fatal(err)
	}
	// Re-applying 30 on a DB that already has the columns must fail atomically and roll back.
	if err := applyCompanyMigration(db, 30, companyWorkspaceDeviceSchema); err == nil {
		t.Fatal("expected duplicate column failure to roll back migration 30")
	}
	if err := db.QueryRow("SELECT max(version) FROM schema_migrations").Scan(&version); err != nil || version != 29 {
		t.Fatalf("after rollback version=%d err=%v, want 29", version, err)
	}
}
