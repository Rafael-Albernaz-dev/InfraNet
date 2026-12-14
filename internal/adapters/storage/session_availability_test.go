package storage

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

const availabilityTestLogin = "synthetic"

var availabilityTestNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func availabilityHistoryRow(t *testing.T, j *journey, device, kind string, startHours, endHours int) {
	t.Helper()
	start := availabilityTestNow.Add(time.Duration(startHours) * time.Hour)
	login, key := availabilityTestLogin, equipment.PPTime(start)
	if kind == "gap" {
		login, key = "", ""
	}
	var end string
	if endHours != 0 {
		end = equipment.PPTime(availabilityTestNow.Add(time.Duration(endHours) * time.Hour))
	}
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: device, login: login, key: key, kind: kind, connected: equipment.PPTime(start), disconnected: end,
	})
}

func availabilityTestView(t *testing.T, j *journey, device string) equipment.PPSessionAvailability {
	t.Helper()
	j.st.now = func() time.Time { return availabilityTestNow }
	view, code := j.st.PPSessionHistory(context.Background(), companyX, equipment.PPInput{
		DeviceID: device, Login: availabilityTestLogin, HistoryDays: 7,
	})
	if code != equipment.OK || view.Availability == nil {
		t.Fatalf("history response missing availability: %v %+v", code, view.Availability)
	}
	return *view.Availability
}

func assertAvailabilityWindow(t *testing.T, got equipment.PPAvailabilityWindow, baseHours int64, percent float64) {
	t.Helper()
	if got.BaseSeconds != baseHours*3600 || got.NoBase || got.Percent == nil || *got.Percent != percent {
		t.Fatalf("expected %d hours and %.1f%%, got %+v", baseHours, percent, got)
	}
}

func assertNoAvailability(t *testing.T, got equipment.PPAvailabilityWindow, baseSeconds int64) {
	t.Helper()
	if !got.NoBase || got.Percent != nil || got.BaseSeconds != baseSeconds {
		t.Fatalf("expected no percent with %d seconds of base, got %+v", baseSeconds, got)
	}
}

func TestSessionAvailabilityUsesFullWindowBeyondHistoryPage(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	availabilityHistoryRow(t, j, id, "session", -800, -480)
	availabilityHistoryRow(t, j, id, "session", -192, -144)
	view := availabilityTestView(t, j, id)
	assertAvailabilityWindow(t, view.Days7, 168, 14.3)
	assertAvailabilityWindow(t, view.Days30, 720, 40)
}

func TestSessionAvailabilityStartsAtFirstObservation(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	availabilityHistoryRow(t, j, id, "session", -20, -5)
	view := availabilityTestView(t, j, id)
	assertAvailabilityWindow(t, view.Days7, 20, 75)
	assertAvailabilityWindow(t, view.Days30, 20, 75)
}

func TestSessionAvailabilityExcludesOnlyRelevantCollectionGaps(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	_, other := setupEquipment(t, j, newEquipment(t, j), 2223)
	availabilityHistoryRow(t, j, id, "session", -30, -20)
	availabilityHistoryRow(t, j, id, "session", -15, -5)
	availabilityHistoryRow(t, j, id, "gap", -25, -17)
	availabilityHistoryRow(t, j, id, "gap", -10, -8)
	availabilityHistoryRow(t, j, other.ID, "gap", -18, -2)
	view := availabilityTestView(t, j, id)
	assertAvailabilityWindow(t, view.Days7, 20, 65)
	assertAvailabilityWindow(t, view.Days30, 20, 65)
}

func TestSessionAvailabilityCountsOngoingSessionThroughNow(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	availabilityHistoryRow(t, j, id, "session", -10, -6)
	availabilityHistoryRow(t, j, id, "session", -3, 0)
	view := availabilityTestView(t, j, id)
	assertAvailabilityWindow(t, view.Days7, 10, 70)
	assertAvailabilityWindow(t, view.Days30, 10, 70)
}

func TestSessionAvailabilityUnionsOverlapsAcrossConcentrators(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	_, other := setupEquipment(t, j, newEquipment(t, j), 2223)
	availabilityHistoryRow(t, j, id, "session", -12, -6)
	availabilityHistoryRow(t, j, other.ID, "session", -9, -3)
	view := availabilityTestView(t, j, id)
	assertAvailabilityWindow(t, view.Days7, 12, 75)
	assertAvailabilityWindow(t, view.Days30, 12, 75)
}

func TestSessionAvailabilityOmitsPercentWithoutBase(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	view := availabilityTestView(t, j, id)
	assertNoAvailability(t, view.Days7, 0)
	assertNoAvailability(t, view.Days30, 0)
	connectedAt := equipment.PPTime(availabilityTestNow.Add(-59 * time.Minute))
	insertHistoryRow(t, j, historyFixtureRow{
		deviceID: id, login: availabilityTestLogin, key: "new", kind: "session", connected: connectedAt,
	})
	view = availabilityTestView(t, j, id)
	assertNoAvailability(t, view.Days7, 3540)
	assertNoAvailability(t, view.Days30, 3540)
}

func TestSessionAvailabilityOmitsPercentAfterConfirmedRemoval(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	availabilityHistoryRow(t, j, id, "session", -10, -6)
	at := equipment.PPTime(availabilityTestNow.Add(-3 * time.Hour))
	// ignored: Only the SQL error is needed in test fixture setup.
	if _, err := j.st.unit.Exec("INSERT INTO ppp_secret_removals VALUES(?,?,'{}',?,?)", id, availabilityTestLogin, at, at); err != nil {
		t.Fatal(err)
	}
	view := availabilityTestView(t, j, id)
	assertNoAvailability(t, view.Days7, 10*3600)
	assertNoAvailability(t, view.Days30, 10*3600)
}

func TestSessionAvailabilityQueryWithinBudgetWith100kSessions(t *testing.T) {
	j, target := ppStoreSetup(t)
	id := target.Device.ID
	_, peer := setupEquipment(t, j, newEquipment(t, j), 2223)
	j.st.now = func() time.Time { return availabilityTestNow }

	// Spread logins across two concentrators and include more than one page for the requested one.
	const fixture = `
		WITH RECURSIVE numbers(i) AS (VALUES(0) UNION ALL SELECT i+1 FROM numbers WHERE i<99999)
		INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,row_json)
		SELECT CASE WHEN i%2=0 THEN ? ELSE ? END,
			CASE WHEN i%2000=0 THEN ? ELSE 'other-'||(i%2000) END,
			i, 'session', strftime('%Y-%m-%dT%H:%M:%SZ', ?, '-'||(60+i/2)||' minutes'),
			strftime('%Y-%m-%dT%H:%M:%SZ', ?, '-'||(30+i/2)||' minutes'), '{}'
		FROM numbers`
	now := equipment.PPTime(availabilityTestNow)
	// ignored: Only the SQL error is needed in test fixture setup.
	if _, err := j.st.unit.Exec(fixture, id, peer.ID, availabilityTestLogin, now, now); err != nil {
		t.Fatal(err)
	}

	in := equipment.PPInput{DeviceID: id, Login: availabilityTestLogin, HistoryDays: 30}
	for range 5 {
		start := time.Now()
		view, code := j.st.PPSessionHistory(context.Background(), companyX, in)
		elapsed := time.Since(start)
		t.Logf("100k sessions, 30d history page and both availability windows: %s", elapsed)
		if elapsed > 50*time.Millisecond {
			t.Fatalf("history query exceeded 50ms: %s", elapsed)
		}
		if code != equipment.OK || len(view.History) != equipment.PageSize || !view.More || view.Availability == nil {
			t.Fatalf("missing data: code=%s, total=%d, more=%t, availability=%v", code, view.Total, view.More, view.Availability)
		}
		assertAvailabilityWindow(t, view.Availability.Days7, 168, 3.3)
		assertAvailabilityWindow(t, view.Availability.Days30, 720, 3.1)
	}
}
