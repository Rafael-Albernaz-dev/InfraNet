package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
)

func TestLogOnlySessionAgesWithoutNewLinesAndFeedsHistoryAndEvents(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	start := time.Now().UTC().Truncate(time.Second)
	end := start.Add(5 * time.Second)
	ctx := context.Background()
	device := target.Device.ID
	saveLogAt(t, j, device, end,
		equipment.LogLine{ID: 1, At: start, Topics: "pppoe,ppp,info", Message: "<pppoe-ana>: authenticated"},
		aceiteLogDrop("ana", end), aceiteLogDrop("bia", end))
	query := equipment.PPInput{DeviceID: device, Login: "ana"}
	cutoff := end.Add(logReasonMatchWindow + time.Minute)
	saveLogAt(t, j, device, cutoff)
	if before, code := j.st.PPSessionHistory(ctx, companyX, query); code != equipment.OK || before.Total != 0 {
		t.Fatalf("premature short-session materialization: %s %+v", code, before.History)
	}
	saveLogAt(t, j, device, cutoff.Add(time.Millisecond))
	saveLogAt(t, j, device, cutoff.Add(time.Second))
	checkLogOnlyHistory(t, j, query, start, end)
	events, total, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{DeviceID: device, Kind: "PPP_SESSION"})
	if code != equipment.OK || total != 2 || len(events) != 2 || events[0].Ended != equipment.PPTime(end) ||
		events[1].Ended != equipment.PPTime(end) {
		t.Fatalf("short sessions in Events: %s total=%d %+v", code, total, events)
	}
}

func checkLogOnlyHistory(t *testing.T, j *journey, query equipment.PPInput, start, end time.Time) {
	t.Helper()
	ctx := context.Background()
	view, code := j.st.PPSessionHistory(ctx, companyX, query)
	if code != equipment.OK || len(view.History) != 1 || view.History[0].Connected != equipment.PPTime(start) ||
		view.History[0].Disconnected != equipment.PPTime(end) || view.History[0].Reason != "A CPE parou de responder" {
		t.Fatalf("short session in history: %s %+v", code, view.History)
	}
	query.Login = "bia"
	withoutStart, code := j.st.PPSessionHistory(ctx, companyX, query)
	if code != equipment.OK || len(withoutStart.History) != 1 || withoutStart.History[0].Connected != "" {
		t.Fatalf("history inferred an unobserved start: %s %+v", code, withoutStart.History)
	}
}

func saveLogAt(t *testing.T, j *journey, device string, now time.Time, lines ...equipment.LogLine) {
	t.Helper()
	ctx := context.Background()
	code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		if err := saveDeviceLogTx(ctx, tx, device, equipment.DeviceLog{Lines: lines}, now); err != nil {
			t.Error(err)
			return equipment.Unavailable
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
}

func TestLogOnlySessionDoesNotDuplicateCoveredTime(t *testing.T) {
	j, target := ppStoreSetup(t)
	drop := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	_, err := j.st.unit.Exec(`INSERT INTO session_history(device_id,login,session_key,kind,connected_at,row_json)
 VALUES(?,'ana','active','session',?,'{}')`, target.Device.ID, equipment.PPTime(drop.Add(-time.Minute)))
	if err != nil {
		t.Fatal(err)
	}
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", drop))
	query := equipment.PPInput{DeviceID: target.Device.ID, Login: "ana"}
	view, code := j.st.PPSessionHistory(context.Background(), companyX, query)
	if code != equipment.OK || view.Total != 1 || len(view.History) != 1 || view.History[0].Disconnected != "" {
		t.Fatalf("covered instant changed or duplicated its open session: %s %+v", code, view.History)
	}
}

func TestLogOnlyDropDoesNotCloseALaterSession(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	device := target.Device.ID
	drop := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	start := equipment.PPTime(drop.Add(time.Nanosecond))
	laterEnd := equipment.PPTime(drop.Add(30 * time.Second))
	_, err := j.st.unit.Exec(`INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,reason,row_json)
 VALUES(?,'ana','later','session',?,?,?,'{}')`, device, start, laterEnd, pppoe.UnknownDisconnectReason)
	if err != nil {
		t.Fatal(err)
	}
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", drop))
	view, code := j.st.PPSessionHistory(ctx, companyX, equipment.PPInput{DeviceID: device, Login: "ana"})
	if code != equipment.OK || len(view.History) != 2 {
		t.Fatalf("expected both nonoverlapping sessions: %s %+v", code, view.History)
	}
	for _, row := range view.History {
		if row.Connected == start && row.Disconnected == laterEnd && row.Reason == pppoe.UnknownDisconnectReason {
			return
		}
	}
	t.Fatalf("the later session changed: %+v", view.History)
}
