package storage

import (
	"testing"
	"time"

	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func dropEventRecordsFixtureSchema(t *testing.T, j *journey) {
	t.Helper()
	rows, err := j.st.unit.Query("SELECT name FROM sqlite_schema WHERE type='trigger' AND name GLOB 'event_records_*'")
	if err != nil {
		t.Fatal(err)
	}
	var triggers []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		triggers = append(triggers, name)
	}
	rows.Close()
	for _, name := range triggers {
		aceiteC2Exec(t, j, "DROP TRIGGER "+name)
	}
	aceiteC2Exec(t, j, `DROP VIEW IF EXISTS event_record_ingest;
		DROP VIEW IF EXISTS event_record_candidates; DROP VIEW IF EXISTS legacy_event_rows;
		DROP VIEW IF EXISTS event_port_duplicates; DROP VIEW IF EXISTS event_port_rates;
		DROP VIEW IF EXISTS event_port_ingest; DROP VIEW IF EXISTS event_session_drop;
		DROP VIEW IF EXISTS stored_events; DROP TABLE IF EXISTS event_evidence; DROP TABLE IF EXISTS event_aliases;
		DROP TABLE IF EXISTS event_backfill; DROP TABLE IF EXISTS event_records;`)

}

func TestEventRecordsOfflinePriorityUsesPersistedRoleAndRecentClients(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	save := func(state pulse.State, when time.Time) {
		t.Helper()
		value := pulse.DeviceStatus{Address: target.Device.Address, State: state, Since: when,
			LastReply: at, CheckedAt: when}
		snap := pulse.Snapshot{Network: pulse.NetworkOK, Devices: map[string]pulse.DeviceStatus{id: value}}
		if err := j.st.SavePresence(t.Context(), companyX, snap, when); err != nil {
			t.Fatal(err)
		}
	}
	aceiteSetRole(t, j, id, string(equipment.RoleOther))
	save(pulse.Online, at)
	save(pulse.Offline, at.Add(time.Second))
	save(pulse.Online, at.Add(2*time.Second))
	aceiteSetRole(t, j, id, string(equipment.RoleAP))
	aceiteC2Exec(t, j, "INSERT INTO ap_client_samples VALUES(?,?,12)", id, equipment.PPTime(at.Add(2*time.Second)))
	save(pulse.Offline, at.Add(3*time.Second))
	rows, total, counts, code := j.st.ListEventPage(t.Context(), companyX, equipment.EventQuery{DeviceID: id, Kind: "OFFLINE"})
	if code != equipment.OK || total != 2 || counts.Critical != 1 || counts.Medium != 1 || counts.Open != 1 {
		t.Fatalf("page code=%s total=%d counts=%+v", code, total, counts)
	}
	if rows[0].Clients == nil || *rows[0].Clients != 12 || rows[0].State != equipment.EventOpen ||
		rows[1].Clients != nil || rows[1].Severity != equipment.EventMedium || rows[1].State != equipment.EventClosed {
		t.Fatalf("offline intervals: %+v", rows)
	}
}

func TestEventRecordsKeepAtlasIDsThroughBackfill(t *testing.T) {
	j, target := ppStoreSetup(t)
	at := time.Now().UTC().Truncate(time.Second)
	aceiteC2Exec(t, j, "DROP TRIGGER event_records_device_pulse_events_insert")
	for i := 1; i <= 3; i++ {
		start := at.Add(-time.Duration(i) * 24 * time.Hour)
		aceiteC2Exec(t, j, "INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at) VALUES(?,'OFFLINE',?,?)",
			target.Device.ID, equipment.PPTime(start), equipment.PPTime(start.Add(time.Minute)))
	}
	project := func() []atlassync.EventItem {
		t.Helper()
		rows, code := j.st.ReadAtlasEvents(t.Context(), companyX, at.Add(-7*24*time.Hour))
		if code != equipment.OK {
			t.Fatal(code)
		}
		events, err := atlassync.BuildEvents(at, rows, func(key string) string { return key })
		if err != nil || len(events) != 3 {
			t.Fatalf("Atlas events=%d error=%v", len(events), err)
		}
		return events
	}
	before := project()
	for i := 0; i <= 3; i++ {
		copied, done, code := j.st.BackfillEventRecords(t.Context(), companyX, 1)
		if code != equipment.OK || copied != min(1, 3-i) || done != (i == 3) {
			t.Fatalf("batch %d: copied=%d done=%t code=%s", i, copied, done, code)
		}
		for k, event := range project() {
			if event.EventID != before[k].EventID {
				t.Fatalf("changed Atlas ID for batch %d event %d", i, k)
			}
		}
	}
}

func TestEventPageReturnsFirstPageWithinBudgetWithOneHundredThousandEvents(t *testing.T) {
	j, target := ppStoreSetup(t)
	aceiteC2Exec(t, j, "UPDATE event_backfill SET done=1")
	now := time.Now().UTC().Truncate(time.Second)
	aceiteC2Exec(t, j, `WITH RECURSIVE seq(x) AS (
		SELECT 1 UNION ALL SELECT x+1 FROM seq WHERE x<100000
	) INSERT INTO event_records(event_id,device_id,type,legacy_kind,severity,state,started_at,source,source_key)
	SELECT printf('fixture:%d',x),?,'device.offline','OFFLINE','medium','point',
		strftime('%Y-%m-%dT%H:%M:%SZ',?,'-'||x||' seconds'),'collector',printf('fixture:%d',x) FROM seq`,
		target.Device.ID, equipment.PPTime(now))
	start := time.Now()
	rows, total, counts, code := j.st.ListEventPage(t.Context(), companyX, equipment.EventQuery{
		From: equipment.PPTime(now.Add(-365 * 24 * time.Hour)), Limit: 50, Priority: []equipment.EventSeverity{equipment.EventMedium},
	})
	elapsed := time.Since(start)
	t.Logf("100000 events, first page: %s", elapsed)
	if code != equipment.OK || len(rows) != 50 || total != 100000 || counts.Medium != total {
		t.Fatalf("page len=%d total=%d counts=%+v code=%s", len(rows), total, counts, code)
	}
	if !raceDetectorEnabled && elapsed > 300*time.Millisecond {
		t.Fatalf("first page took %s, budget 300 ms", elapsed)
	}
}

func TestEventRecordsCombinePortSpeedEvidenceAndCloseLinkOutage(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	stamp := equipment.PPTime(at)
	aceiteC2Exec(t, j, `INSERT INTO device_equipment_events VALUES(?,?,?,?,?,?)`,
		id, stamp, at.Unix(), "port_change", "ether7",
		`{"before_port":{"running":true,"speed_bps":1000000000},"port":{"running":true,"speed_bps":100000000}}`)
	rows, total, code := j.st.ListEvents(t.Context(), companyX, equipment.EventQuery{DeviceID: id, Kind: "PORT"})
	if code != equipment.OK || total != 1 || rows[0].Before != "1 Gbps" || rows[0].After != "100 Mbps" {
		t.Fatalf("port snapshot: total=%d rows=%+v code=%s", total, rows, code)
	}
	snapshotID := rows[0].ID
	down := equipment.PPTime(at.Add(-time.Minute))
	logAt := equipment.PPTime(at.Add(-time.Second))
	aceiteC2Exec(t, j, `INSERT INTO device_events(device_id,kind,subject,at,before_value,after_value,source)
	 VALUES(?,'PORT_DOWN','ether7',?,'','','router_log'),
	 (?,'PORT_SPEED','ether7',?,'1G full','100M full','router_log'),
	 (?,'PORT_UP','ether7',?,'','100M full','router_log')`, id, down, id, logAt, id, logAt)
	rows, total, code = j.st.ListEvents(t.Context(), companyX, equipment.EventQuery{DeviceID: id, Kind: "PORT"})
	if code != equipment.OK || total != 2 {
		t.Fatalf("one speed change and one outage: total=%d code=%s", total, code)
	}
	for _, row := range rows {
		if row.Kind == "PORT_DOWN" && (row.State != equipment.EventClosed || row.Ended != logAt) {
			t.Fatalf("port outage remains open: %+v", row)
		}
	}
	rows, total, code = j.st.ListEvents(t.Context(), companyX, equipment.EventQuery{EventID: snapshotID})
	if code != equipment.OK || total != 1 || rows[0].Kind != "PORT_SPEED" || len(rows[0].Evidence) != 2 {
		t.Fatalf("merged port event: total=%d rows=%+v code=%s", total, rows, code)
	}
}

func TestEventRecordsOnlineIsAPointBeforeAndAfterBackfill(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	start := "2026-11-19T14:00:00Z"
	later := "2026-11-19T15:00:00Z"
	for _, trigger := range []string{"device_pulse_events", "device_events", "network_events", "collector_connectivity_events"} {
		aceiteC2Exec(t, j, "DROP TRIGGER event_records_"+trigger+"_insert")
	}
	aceiteC2Exec(t, j, `INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at)
		VALUES(?,'ONLINE',?,''),(?, 'ONLINE', ?, ?),(?, 'OFFLINE', ?, ''),(?, 'READ_FAILING', ?, '')`,
		id, start, id, "2026-11-19T13:00:00Z", later, id, later, id, later)
	aceiteC2Exec(t, j, `INSERT INTO device_events(device_id,kind,subject,at,source)
		VALUES(?,'PORT_DOWN','ether7',?,'router_log')`, id, later)
	aceiteC2Exec(t, j, "INSERT INTO network_events(kind,started_at) VALUES('NO_NETWORK',?)", later)
	aceiteC2Exec(t, j, "INSERT INTO collector_connectivity_events(kind,started_at) VALUES('EDGE_NO_RESPONSE',?)", later)
	assertOnlineEventsArePoints(t, j, id, start)
	assertEventIntervalsStayOpen(t, j)
	for {
		// ignored: The public projection also covers events still in the legacy stream.
		_, done, code := j.st.BackfillEventRecords(t.Context(), companyX, 1)
		if code != equipment.OK {
			t.Fatal(code)
		}
		if done {
			break
		}
	}
	assertOnlineEventsArePoints(t, j, id, start)
	assertEventIntervalsStayOpen(t, j)
}

func assertOnlineEventsArePoints(t *testing.T, j *journey, id, start string) {
	t.Helper()
	query := equipment.EventQuery{DeviceID: id, Kind: "ONLINE"}
	rows, total, counts, code := j.st.ListEventPage(t.Context(), companyX, query)
	if code != equipment.OK || total != 2 || len(rows) != 2 || counts.Open != 0 {
		t.Fatalf("ONLINE page total=%d counts=%+v rows=%v code=%s", total, counts, rows, code)
	}
	if rows[0].Started != start {
		t.Fatalf("ONLINE events sorted by following outage: %v", rows)
	}
	for _, row := range rows {
		if row.State != equipment.EventPoint || row.Ended != row.Started || row.LastSeen != row.Started {
			t.Fatalf("ONLINE should be a point at recovery: %+v", row)
		}
	}
}

func assertEventIntervalsStayOpen(t *testing.T, j *journey) {
	t.Helper()
	rows, total, counts, code := j.st.ListEventPage(t.Context(), companyX, equipment.EventQuery{OpenOnly: true})
	expected := map[string]bool{"OFFLINE": true, "READ_FAILING": true, "PORT_DOWN": true, "NO_NETWORK": true, "EDGE_NO_RESPONSE": true}
	if code != equipment.OK || total != len(expected) || len(rows) != len(expected) || counts.Open != len(expected) {
		t.Fatalf("open page total=%d counts=%+v rows=%v code=%s", total, counts, rows, code)
	}
	for _, row := range rows {
		if !expected[row.Kind] || row.State != equipment.EventOpen || row.Ended != "" {
			t.Fatalf("unexpected interval in open page: %+v", row)
		}
		delete(expected, row.Kind)
	}
}
