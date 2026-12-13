package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

// Aceite L-COLETOR-2A (Claude, 11/12/2026). Contrato único de evento:
// docs/decisions/PROPOSTA-EVENTOS-COLETOR-2.md §2, §3 e §5, com as decisões V1 a V6.
// Vermelho até existir a tabela event_records e a cópia do histórico.

type aceiteEventRecord struct {
	Type, Legacy, Severity, SeverityReason, State string
	Started, Ended, SourceKey                     string
	Maintenance                                   int
}

func aceiteEventRecords(t *testing.T, j *journey, deviceID, legacy string) []aceiteEventRecord {
	t.Helper()
	rows, err := j.st.unit.Query("SELECT type,legacy_kind,severity,severity_reason,state,started_at,ended_at,"+
		"source_key,in_maintenance FROM event_records WHERE device_id=? AND legacy_kind=? ORDER BY started_at",
		deviceID, legacy)
	if err != nil {
		t.Fatalf("event_records: %v", err)
	}
	defer rows.Close()
	var out []aceiteEventRecord
	for rows.Next() {
		var r aceiteEventRecord
		if err = rows.Scan(&r.Type, &r.Legacy, &r.Severity, &r.SeverityReason, &r.State,
			&r.Started, &r.Ended, &r.SourceKey, &r.Maintenance); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func aceiteSetRole(t *testing.T, j *journey, deviceID, role string) {
	t.Helper()
	// ignored: Only the SQL error matters for the test setup.
	if _, err := j.st.unit.Exec("UPDATE devices SET role=? WHERE id=?", role, deviceID); err != nil {
		t.Fatal(err)
	}
}

func aceiteOutage(t *testing.T, j *journey, target equipment.PPTarget, at time.Time) {
	t.Helper()
	ctx := context.Background()
	tracker := pulse.NewTracker()
	a := pulse.Target{ID: target.Device.ID, Address: target.Device.Address}
	var role string
	if err := j.st.unit.QueryRow("SELECT role FROM devices WHERE id=?", target.Device.ID).Scan(&role); err != nil {
		t.Fatal(err)
	}
	peer := elsewherePeer(t, j, target) // elsewherePeer promove o alvo a Concentrador; devolve o papel do teste.
	aceiteSetRole(t, j, target.Device.ID, role)
	other := pulse.Target{ID: peer.Device.ID, Address: peer.Device.Address}
	tracker.Sync([]pulse.Target{a, other})
	for i, outcome := range []pulse.Outcome{pulse.Reply, pulse.NoReply, pulse.NoReply, pulse.NoReply, pulse.NoReply, pulse.Reply} {
		now := at.Add(time.Duration(i*10) * time.Second)
		tracker.Record(other, pulse.Reply, now)
		tracker.Record(a, outcome, now)
		if err := j.st.SavePresence(ctx, companyX, tracker.Snapshot(now), now); err != nil {
			t.Fatal(err)
		}
	}
}

// V1 e §2: uma queda vira um evento só, encerrado na volta, com a prioridade e o motivo dela.
func TestAceiteColetor2AConcentratorOutageIsOneCriticalClosedRecord(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	aceiteSetRole(t, j, target.Device.ID, string(equipment.RoleConcentrator))
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	aceiteOutage(t, j, target, at)
	got := aceiteEventRecords(t, j, target.Device.ID, "OFFLINE")
	if len(got) != 1 {
		t.Fatalf("want one OFFLINE record, got %+v", got)
	}
	r := got[0]
	if r.Severity != "critical" || r.SeverityReason == "" || r.State != "closed" || r.Type == "" || r.SourceKey == "" {
		t.Fatalf("concentrator outage: %+v", r)
	}
	if r.Started != equipment.PPTime(at) || r.Ended != equipment.PPTime(at.Add(50*time.Second)) {
		t.Fatalf("outage interval: %+v", r)
	}
}

// V1: OFFLINE de quem não é borda, concentrador nem AP com clientes é Médio.
func TestAceiteColetor2AOtherDeviceOutageIsMedium(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	aceiteSetRole(t, j, target.Device.ID, string(equipment.RoleOther))
	aceiteOutage(t, j, target, time.Now().UTC().Truncate(time.Second).Add(-time.Hour))
	got := aceiteEventRecords(t, j, target.Device.ID, "OFFLINE")
	if len(got) != 1 || got[0].Severity != "medium" || got[0].State != "closed" {
		t.Fatalf("other device outage: %+v", got)
	}
}

// §3: Manutenção rebaixa para Baixo e o motivo fica escrito.
func TestAceiteColetor2AMaintenanceOutageIsLow(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	aceiteSetRole(t, j, target.Device.ID, string(equipment.RoleConcentrator))
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	save := func(state pulse.State, when time.Time, maint bool) {
		t.Helper()
		value := pulse.DeviceStatus{Address: target.Device.Address, State: state, Since: when,
			LastReply: at, CheckedAt: when, InMaintenance: maint}
		snap := pulse.Snapshot{Network: pulse.NetworkOK, Devices: map[string]pulse.DeviceStatus{target.Device.ID: value}}
		if err := j.st.SavePresence(ctx, companyX, snap, when); err != nil {
			t.Fatal(err)
		}
	}
	save(pulse.Online, at, false)
	save(pulse.Offline, at.Add(time.Minute), true)
	got := aceiteEventRecords(t, j, target.Device.ID, "OFFLINE")
	if len(got) != 1 || got[0].Severity != "low" || got[0].Maintenance != 1 || got[0].SeverityReason == "" {
		t.Fatalf("maintenance outage: %+v", got)
	}
}

func aceiteSeedLegacy(t *testing.T, j *journey, deviceID string, at time.Time) {
	t.Helper()
	stmts := []struct {
		q    string
		args []any
	}{
		{"INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at) VALUES(?,?,?,?)",
			[]any{deviceID, "OFFLINE", equipment.PPTime(at), equipment.PPTime(at.Add(time.Minute))}},
		{"INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at) VALUES(?,?,?,?)",
			[]any{deviceID, "OFFLINE", equipment.PPTime(at.Add(time.Hour)), equipment.PPTime(at.Add(61 * time.Minute))}},
		{"INSERT INTO device_equipment_events(device_id,stamp,at,kind,name,row_json) VALUES(?,?,?,?,?,?)",
			[]any{deviceID, equipment.PPTime(at.Add(2 * time.Hour)), at.Add(2 * time.Hour).Unix(), "reboot", "", "{}"}},
		{"INSERT INTO network_events(kind,started_at,ended_at,devices,members_json) VALUES(?,?,?,?,?)",
			[]any{"BURST", equipment.PPTime(at.Add(3 * time.Hour)), equipment.PPTime(at.Add(3*time.Hour + time.Minute)), 3, "[]"}},
	}
	for _, s := range stmts {
		// ignored: Only the SQL error matters for the seed.
		if _, err := j.st.unit.Exec(s.q, s.args...); err != nil {
			t.Fatal(err)
		}
	}
}

func aceiteCount(t *testing.T, j *journey, q string, args ...any) int {
	t.Helper()
	var n int
	if err := j.st.unit.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// §5: a cópia anda em lotes, recomeça sem duplicar e preserva tipo antigo e início exatos
// (o event_id do Atlas é calculado deles).
func TestAceiteColetor2ABackfillIsBatchedResumableAndKeepsLegacyIdentity(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	at := time.Now().UTC().Truncate(time.Second).Add(-30 * 24 * time.Hour)
	aceiteSeedLegacy(t, j, target.Device.ID, at)
	ctx := context.Background()
	first, done, code := j.st.BackfillEventRecords(ctx, companyX, 2)
	if code != equipment.OK || first > 2 || done {
		t.Fatalf("first batch: copied=%d done=%v code=%s", first, done, code)
	}
	for range 10 {
		if _, done, code = j.st.BackfillEventRecords(ctx, companyX, 2); code != equipment.OK || done {
			break
		}
	}
	if !done {
		t.Fatal("backfill never finished")
	}
	total := aceiteCount(t, j, "SELECT COUNT(*) FROM event_records")
	if _, _, code = j.st.BackfillEventRecords(ctx, companyX, 2); code != equipment.OK {
		t.Fatal(code)
	}
	if again := aceiteCount(t, j, "SELECT COUNT(*) FROM event_records"); again != total {
		t.Fatalf("second run duplicated: %d -> %d", total, again)
	}
	checks := []struct{ device, legacy, started string }{
		{target.Device.ID, "OFFLINE", equipment.PPTime(at)},
		{target.Device.ID, "OFFLINE", equipment.PPTime(at.Add(time.Hour))},
		{target.Device.ID, "REBOOT", equipment.PPTime(at.Add(2 * time.Hour))},
		{"", "BURST", equipment.PPTime(at.Add(3 * time.Hour))},
	}
	for _, c := range checks {
		if n := aceiteCount(t, j, "SELECT COUNT(*) FROM event_records WHERE device_id=? AND legacy_kind=? AND started_at=?",
			c.device, c.legacy, c.started); n != 1 {
			t.Fatalf("legacy %s at %s copied %d times", c.legacy, c.started, n)
		}
	}
	if burst := aceiteEventRecords(t, j, "", "BURST"); len(burst) != 1 || burst[0].Severity != "critical" {
		t.Fatalf("burst of 3 must be critical: %+v", burst)
	}
}

// §2 e E3: 1 ano contado do fim; evento em curso nunca sai.
func TestAceiteColetor2ARetentionIsOneYearFromEndAndKeepsOpenEvents(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	now := time.Now().UTC().Truncate(time.Second)
	day := 24 * time.Hour
	rows := []struct {
		key, state     string
		started, ended time.Time
	}{
		{"aceite-old", "closed", now.Add(-400 * day), now.Add(-399 * day)},
		{"aceite-kept", "closed", now.Add(-370 * day), now.Add(-200 * day)},
		{"aceite-open", "open", now.Add(-500 * day), time.Time{}},
	}
	for _, r := range rows {
		ended := ""
		if !r.ended.IsZero() {
			ended = equipment.PPTime(r.ended)
		}
		// ignored: Only the SQL error matters for the seed.
		if _, err := j.st.unit.Exec("INSERT INTO event_records(event_id,device_id,type,legacy_kind,severity,state,"+
			"started_at,ended_at,source,source_key) VALUES(?,?,?,?,?,?,?,?,?,?)",
			r.key, target.Device.ID, "device.offline", "OFFLINE", "medium", r.state,
			equipment.PPTime(r.started), ended, "collector", r.key); err != nil {
			t.Fatal(err)
		}
	}
	code := j.st.ppWrite(context.Background(), companyX, func(tx *sql.Tx) equipment.Code {
		if err := pulseHistoryGC(context.Background(), tx, now); err != nil {
			t.Fatal(err)
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
	for key, want := range map[string]int{"aceite-old": 0, "aceite-kept": 1, "aceite-open": 1} {
		if n := aceiteCount(t, j, "SELECT COUNT(*) FROM event_records WHERE source_key=?", key); n != want {
			t.Fatalf("%s: want %d rows, got %d", key, want, n)
		}
	}
}
