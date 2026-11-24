package storage

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

type historyFixtureRow struct {
	deviceID, login, key, kind, connected, disconnected, reason string
}

func insertHistoryRow(t *testing.T, j *journey, r historyFixtureRow) {
	t.Helper()
	// ignored: Only the SQL error is needed in test fixture setup.
	_, err := j.st.unit.Exec(
		`INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,reason,row_json)
		 VALUES(?,?,?,?,?,?,?,'{"login":"`+r.login+`"}')`,
		r.deviceID, r.login, r.key, r.kind, r.connected, r.disconnected, r.reason,
	)
	if err != nil {
		t.Fatal(err)
	}
}

func assertAllDropsOrderAndDevices(t *testing.T, rows []equipment.PPSessionHistory) {
	t.Helper()
	if rows[0].Kind != "gap" {
		t.Fatalf("expected newest entry to be gap, got %+v", rows[0])
	}
	seenDevices := map[string]bool{}
	for i, row := range rows {
		if row.Disconnected == "" {
			t.Fatalf("open session leaked into drops list: %+v", row)
		}
		seenDevices[row.DeviceID] = true
		if i > 0 && row.Disconnected > rows[i-1].Disconnected {
			t.Fatalf("not newest-first at %d: %s > %s", i, row.Disconnected, rows[i-1].Disconnected)
		}
	}
	if len(seenDevices) != 3 {
		t.Fatalf("expected drops from all 3 concentrators, got %d", len(seenDevices))
	}
}

func TestSessionHistoryAllConcentratorsAndPagination(t *testing.T) {
	t.Parallel()
	j, dev1 := ppStoreSetup(t)
	dev2 := elsewherePeer(t, j, dev1)
	dev3 := elsewherePeer(t, j, dev1)
	base := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	j.st.now = func() time.Time { return base }

	devices := []string{dev1.Device.ID, dev2.Device.ID, dev3.Device.ID}
	for i := range 20 {
		insertHistoryRow(t, j, historyFixtureRow{
			deviceID:     devices[i%3],
			login:        fmt.Sprintf("cli-%02d", i),
			key:          fmt.Sprintf("k-%d", i),
			kind:         "session",
			connected:    equipment.PPTime(base.Add(-time.Duration(25-i) * time.Minute)),
			disconnected: equipment.PPTime(base.Add(-time.Duration(20-i) * time.Minute)),
			reason:       "peer-request",
		})
	}
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: dev1.Device.ID, login: "open-cli", key: "k-open", kind: "session",
		connected: equipment.PPTime(base.Add(-2 * time.Minute)),
	})
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: dev2.Device.ID, kind: "gap",
		connected:    equipment.PPTime(base.Add(-3 * time.Minute)),
		disconnected: equipment.PPTime(base.Add(-30 * time.Second)),
		reason:       "Lacuna de coleta",
	})

	page1, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{HistoryPeriod: "7d"})
	if code != equipment.OK || page1.Total != 21 || len(page1.History) != equipment.PageSize || !page1.More {
		t.Fatalf("page1: code=%s total=%d len=%d more=%v", code, page1.Total, len(page1.History), page1.More)
	}
	assertAllDropsOrderAndDevices(t, page1.History)

	page2, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{
		HistoryPeriod:     "7d",
		HistoryGeneration: page1.HistoryGeneration,
		Offset:            page1.NextOffset,
	})
	if code != equipment.OK || page2.Total != 21 || len(page2.History) != 5 || page2.More {
		t.Fatalf("page2: code=%s total=%d len=%d more=%v", code, page2.Total, len(page2.History), page2.More)
	}
}

func TestSessionHistoryPeriodTodayVersus24hWithFixedLocalClock(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	brt := time.FixedZone("BRT", -3*3600)
	nowLocal := time.Date(2026, 11, 24, 9, 0, 0, 0, brt)
	j.st.now = func() time.Time { return nowLocal }

	todayDrop := time.Date(2026, 11, 24, 1, 0, 0, 0, brt)
	yesterdayLate := time.Date(2026, 11, 23, 22, 0, 0, 0, brt)
	yesterdayEarly := time.Date(2026, 11, 23, 8, 0, 0, 0, brt)

	for _, tc := range []struct {
		login, key string
		at         time.Time
	}{{"a", "k1", todayDrop}, {"b", "k2", yesterdayLate}, {"c", "k3", yesterdayEarly}} {
		insertHistoryRow(t, j, historyFixtureRow{
			deviceID: target.Device.ID, login: tc.login, key: tc.key, kind: "session",
			connected: equipment.PPTime(tc.at.Add(-time.Hour)), disconnected: equipment.PPTime(tc.at), reason: "r",
		})
	}

	today, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{
		DeviceID: target.Device.ID, HistoryPeriod: "today",
	})
	if code != equipment.OK || today.Total != 1 || today.History[0].Login != "a" {
		t.Fatalf("today: code=%s total=%d rows=%+v", code, today.Total, today.History)
	}

	h24, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{
		DeviceID: target.Device.ID, HistoryPeriod: "24h",
	})
	if code != equipment.OK || h24.Total != 2 || h24.History[0].Login != "a" || h24.History[1].Login != "b" {
		t.Fatalf("24h: code=%s total=%d rows=%+v", code, h24.Total, h24.History)
	}
}

func TestSessionHistoryOutageSecondsAndStillOut(t *testing.T) {
	t.Parallel()
	j, dev1 := ppStoreSetup(t)
	dev2 := elsewherePeer(t, j, dev1)
	base := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	j.st.now = func() time.Time { return base }

	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: dev1.Device.ID, login: "ana", key: "k1", kind: "session",
		connected: equipment.PPTime(base.Add(-20 * time.Minute)), disconnected: equipment.PPTime(base.Add(-10 * time.Minute)),
		reason: "peer-request",
	})
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: dev2.Device.ID, login: "ana", key: "k2", kind: "session",
		connected: equipment.PPTime(base.Add(-9 * time.Minute)),
	})
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: dev1.Device.ID, login: "ana", key: "k3", kind: "session",
		connected: equipment.PPTime(base.Add(-7 * time.Minute)),
	})
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: dev1.Device.ID, login: "bruno", key: "k4", kind: "session",
		connected: equipment.PPTime(base.Add(-15 * time.Minute)), disconnected: equipment.PPTime(base.Add(-5 * time.Minute)),
		reason: "nas-error",
	})

	view, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{
		DeviceID: dev1.Device.ID, HistoryPeriod: "24h",
	})
	if code != equipment.OK || view.Total != 2 {
		t.Fatalf("code=%s total=%d rows=%+v", code, view.Total, view.History)
	}
	bruno, ana := view.History[0], view.History[1]
	if bruno.Login != "bruno" || bruno.OutageSeconds != nil || !bruno.StillOut {
		t.Fatalf("bruno expected still_out=true without outage_seconds, got %+v", bruno)
	}
	if ana.Login != "ana" || ana.OutageSeconds == nil || *ana.OutageSeconds != 180 || ana.StillOut {
		t.Fatalf("ana expected outage_seconds=180 on same concentrator, got %+v", ana)
	}
}

func TestSessionHistoryAllDrops100kWithinBudget(t *testing.T) {
	j, target := ppStoreSetup(t)
	base := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	j.st.now = func() time.Time { return base }

	tx, err := j.st.unit.Begin()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(
		`INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,reason,row_json)
		 VALUES(?,?,?,'session',?,?,?,'{}')`,
	)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 100_000 {
		disc := equipment.PPTime(base.Add(-time.Duration(i) * time.Minute))
		conn := equipment.PPTime(base.Add(-time.Duration(i+5) * time.Minute))
		if _, err := stmt.Exec(target.Device.ID, fmt.Sprintf("u-%d", i%2000), fmt.Sprintf("k-%d", i), conn, disc, "peer-request"); err != nil {
			t.Fatal(err)
		}
	}
	if err := stmt.Close(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	view, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{HistoryPeriod: "90d"})
	elapsed := time.Since(start)
	t.Logf("100k session_history all-drops 90d query: total=%d elapsed=%s", view.Total, elapsed)
	if code != equipment.OK || len(view.History) != equipment.PageSize || view.Total != 100_000 {
		t.Fatalf("code=%s total=%d len=%d", code, view.Total, len(view.History))
	}
	if elapsed > 200*time.Millisecond {
		t.Fatalf("100k history query exceeded 200ms budget: %s", elapsed)
	}
}
