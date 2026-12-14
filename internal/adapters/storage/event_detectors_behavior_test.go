package storage

import (
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

var detectorTestNow = time.Date(2026, 12, 13, 20, 0, 0, 0, time.UTC)

func detectorExpect(t *testing.T, j *journey, id, kind, state string) string {
	t.Helper()
	rows := aceiteEventRecords(t, j, id, kind)
	if state == "" {
		if len(rows) != 0 {
			t.Fatalf("unexpected %s: %+v", kind, rows)
		}
		return ""
	}
	if len(rows) != 1 || rows[0].State != state {
		t.Fatalf("expected one %s %s: %+v", state, kind, rows)
	}
	return rows[0].SourceKey
}

func TestDetectorLinksOnlyProvenAPDropsAndSkipsClientFlapping(t *testing.T) {
	j, target := ppStoreSetup(t)
	conc := target.Device.ID
	ap := detectorCloneDevice(t, j, conc, "fixture-ap")
	now := detectorTestNow
	for n := 1; n <= 3; n++ {
		at := now.Add(time.Duration(n-4) * 8 * time.Minute)
		aceite2BExec(t, j, `INSERT INTO device_events(device_id,kind,subject,at,before_value,after_value,source)
			VALUES(?,'AP_CLIENTS_LOST','',?,'30','18','collector')`, ap, equipment.PPTime(at))
		for i := 1; i <= 12; i++ {
			login := fmt.Sprintf("probe-client-%d", i)
			if n == 1 {
				aceite2BExec(t, j, `INSERT INTO radio_links VALUES(?,?,?,json_object('ap_id',?,'confirmed_at',?))`,
					conc, equipment.PPScope, login, ap, equipment.PPTime(now.Add(-time.Hour)))
			}
			aceite2BDrop(t, j, conc, login, n, at.Add(time.Minute))
		}
	}
	aceite2BDrop(t, j, conc, "unlinked", 1, now.Add(-7*time.Minute))
	aceite2BRun(t, j, now)
	detectorExpect(t, j, conc, "CLIENT_FLAPPING", "")
	const grouped = `SELECT count(*) FROM event_records child JOIN event_records parent ON parent.event_id=child.parent_id
		WHERE child.legacy_kind='PPP_SESSION' AND parent.legacy_kind='AP_CLIENTS_LOST' AND child.subject<>'unlinked'`
	if n := aceiteEvCount(t, j, grouped); n != 36 {
		t.Fatalf("grouped=%d, want 36", n)
	}
	detectorCheckGroupedView(t, j, ap)
}

func detectorCheckGroupedView(t *testing.T, j *journey, ap string) {
	t.Helper()
	ctx := t.Context()
	const unlinked = "SELECT count(*) FROM event_records WHERE subject='unlinked' AND parent_id IS NULL"
	if n := aceiteEvCount(t, j, unlinked); n != 1 {
		t.Fatalf("unlinked drops=%d", n)
	}
	rows, _, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{DeviceID: ap, Kind: "AP_CLIENTS_LOST"})
	if code != equipment.OK || len(rows) != 3 {
		t.Fatalf("AP events: %s %+v", code, rows)
	}
	details, _, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{EventID: rows[0].ID})
	if code != equipment.OK || len(details) != 1 || len(details[0].Evidence) != 13 {
		t.Fatalf("AP event detail: %s %+v", code, details)
	}
	visible, _, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{Kind: "PPP_SESSION", HideGrouped: true})
	if code != equipment.OK || len(visible) != 1 || visible[0].Subject != "unlinked" {
		t.Fatalf("visible individual drops: %s %+v", code, visible)
	}
}

func detectorCloneDevice(t *testing.T, j *journey, source, id string) string {
	t.Helper()
	aceite2BExec(t, j, `INSERT INTO devices(id,name,address,port,transport,revision,active,fingerprint,trust_origin)
		SELECT ?,?,address,port,transport,revision,active,fingerprint,trust_origin FROM devices WHERE id=?`, id, id, source)
	return id
}

func TestDetectorSuppressesNetworkDependentEventsWhileCollectorIsOffline(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	aceite2BExec(t, j, `INSERT INTO network_events(kind,started_at,reason) VALUES('NO_NETWORK',?,'local_offline')`,
		equipment.PPTime(now.Add(-time.Hour)))
	for i := 0; i < 3; i++ {
		aceite2BDrop(t, j, id, "local-test", i, now.Add(-time.Duration(i+1)*time.Minute))
	}
	aceite2BPingBuckets(t, j, id, now, 30, 240)
	aceite2BExec(t, j, "UPDATE monitoring_device_buckets SET ping_probes=2 WHERE device_id=?", id)
	aceite2BRun(t, j, now)
	for _, kind := range []string{"LATENCY_HIGH", "PACKET_LOSS", "CLIENT_FLAPPING"} {
		detectorExpect(t, j, id, kind, "")
	}
}

func TestDetectorUsesMaintenancePriorityAndResumesSameEpisodeAfterRestart(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	aceite2BExec(t, j, "UPDATE devices SET maintenance_until=? WHERE id=?", equipment.PPTime(now.Add(time.Hour)), id)
	for i := 1; i <= 3; i++ {
		aceite2BDrop(t, j, id, "local-test", i, now.Add(-time.Duration(i)*time.Minute))
	}
	aceite2BRun(t, j, now)
	first := detectorExpect(t, j, id, "CLIENT_FLAPPING", "open")
	detectorReopenCompany(t, j)
	aceite2BDrop(t, j, id, "local-test", 4, now.Add(time.Minute))
	aceite2BRun(t, j, now.Add(time.Minute))
	if got := detectorExpect(t, j, id, "CLIENT_FLAPPING", "open"); got != first {
		t.Fatalf("restart changed episode %s to %s", first, got)
	}
	rows := aceiteEventRecords(t, j, id, "CLIENT_FLAPPING")
	if rows[0].Severity != "low" || rows[0].Maintenance != 1 || rows[0].SeverityReason != "Equipamento em manutenção programada." {
		t.Fatalf("maintenance priority: %+v", rows)
	}
	aceite2BRun(t, j, now.Add(61*time.Minute))
	detectorExpect(t, j, id, "CLIENT_FLAPPING", "closed")
}

func detectorReopenCompany(t *testing.T, j *journey) {
	t.Helper()
	dir := j.st.dir
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	j.st = reopened
}

func TestDetectorGroupsOnlyMembersOfRecordedBurst(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	stamp := equipment.PPTime(now)
	aceite2BExec(t, j, `INSERT INTO network_events(id,kind,started_at,devices) VALUES(14,'BURST',?,3)`, stamp)
	for i := 0; i < 4; i++ {
		dev := detectorCloneDevice(t, j, id, fmt.Sprintf("fixture-router-%d", i))
		var burst any
		if i < 3 {
			burst = 14
		}
		aceite2BExec(t, j, `INSERT INTO device_pulse_events(device_id,kind,started_at,burst_id) VALUES(?,'OFFLINE',?,?)`, dev, stamp, burst)
	}
	aceite2BRun(t, j, now)
	aceite2BRun(t, j, now)
	const query = `SELECT count(*) FROM event_records WHERE legacy_kind='OFFLINE' AND parent_id='network_events:14:'||?`
	var count int
	if err := j.st.unit.QueryRow(query, stamp).Scan(&count); err != nil || count != 3 {
		t.Fatalf("burst children=%d: %v", count, err)
	}
}
