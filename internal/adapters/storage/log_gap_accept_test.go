package storage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-EVENTOS-AP (10/12/2026). Medido no coletor real: 242 de 242 leituras
// limitadas tocavam a marca salva, ou seja, nenhuma linha se perdeu.
const aceiteGapCount = "SELECT COUNT(*) FROM events WHERE kind='LOG_GAP'"

func aceiteGapLines(first, last int, t0 time.Time) equipment.DeviceLog {
	out := equipment.DeviceLog{MaxID: uint64(last), Limited: true}
	for i := first; i <= last; i++ {
		out.Lines = append(out.Lines, equipment.LogLine{
			ID: uint64(i), At: t0.Add(time.Duration(i) * time.Second),
			Topics: "system,info", Message: fmt.Sprintf("linha %d", i),
		})
	}
	return out
}

func aceiteGapSave(t *testing.T, j *journey, target equipment.PPTarget, d equipment.DeviceLog) int {
	t.Helper()
	if c := j.st.SaveDeviceLog(context.Background(), companyX, target, d); c != equipment.OK {
		t.Fatal(c)
	}
	return aceiteEvCount(t, j, aceiteGapCount)
}

func TestAceiteLogGapOnlyWhenLinesWereLost(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)

	if n := aceiteGapSave(t, j, target, aceiteGapLines(1, 100, t0)); n != 0 {
		t.Fatalf("first read ever is not a gap: got %d", n)
	}
	// SSH reopened: the cursor restarts and the last 100 lines overlap the saved mark.
	if n := aceiteGapSave(t, j, target, aceiteGapLines(51, 150, t0)); n != 0 {
		t.Fatalf("overlapping read lost nothing: got %d", n)
	}
	if n := aceiteGapSave(t, j, target, aceiteGapLines(301, 400, t0)); n != 1 {
		t.Fatalf("lines 151-300 were lost: got %d gaps", n)
	}
	rows, total, code := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{Kind: "LOG_GAP"})
	if code != equipment.OK || total != 1 || len(rows) != 1 {
		t.Fatalf("gap not listed: code=%s total=%d", code, total)
	}
	from, to := equipment.PPTime(t0.Add(150*time.Second)), equipment.PPTime(t0.Add(301*time.Second))
	if rows[0].Before != from || rows[0].After != to {
		t.Fatalf("gap must say the missing interval: before=%q after=%q", rows[0].Before, rows[0].After)
	}
}
