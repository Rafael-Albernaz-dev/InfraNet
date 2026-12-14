//go:build !race

package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Measure the wall-time budget in the normal build. The race suite exercises
// the detector journeys with instrumentation and has no wall-time budget.
func TestDetectorRoundAtTwoThousandDevices(t *testing.T) {
	j, target := ppStoreSetup(t)
	now := detectorTestNow
	tx, err := j.st.unit.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	seedDetectorBudget(t, tx, target.Device.ID, now)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		start := time.Now()
		if code := j.st.RunEventDetectors(context.Background(), companyX, now); code != equipment.OK {
			t.Fatal(code)
		}
		elapsed := time.Since(start)
		t.Logf("2,000 devices, 20,000 sessions and 60,000 buckets: %v", elapsed)
		if elapsed > 200*time.Millisecond {
			t.Errorf("detector round took %v, budget is 200 ms", elapsed)
		}
	}
}

func seedDetectorBudget(t *testing.T, tx *sql.Tx, id string, now time.Time) {
	t.Helper()
	const numbers = "WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<?) "
	queries := []struct {
		sql  string
		args []any
	}{
		{numbers + `INSERT INTO devices(id,name,address,port,transport,revision,active,fingerprint,trust_origin)
			SELECT 'bench-'||n,'Bench '||n,address,port,transport,revision,active,fingerprint,trust_origin
			FROM seq CROSS JOIN devices WHERE id=?`, []any{1999, id}},
		{numbers + `INSERT INTO monitoring_device_buckets(device_id,resolution,bucket,ping_probes,ping_replies,ping_rtt_n,
			ping_sum_x10,cpu_min_x10,cpu_max_x10,cpu_n)
			SELECT id,10,?-10*(n-1),1,1,1,200,420,420,1 FROM seq CROSS JOIN devices`, []any{30, now.Unix()}},
		{numbers + `INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,reason,row_json)
			SELECT ?, 'bench-login-'||n,'bench-key-'||n,'session',?,
				CASE WHEN n%5=0 THEN ? ELSE '' END,'peer-request','{}' FROM seq`,
			[]any{20000, id, equipment.PPTime(now.Add(-35 * time.Minute)), equipment.PPTime(now.Add(-5 * time.Minute))}},
	}
	for _, query := range queries {
		// ignored: Only the SQL error is needed to seed the synthetic company.
		if _, err := tx.ExecContext(t.Context(), query.sql, query.args...); err != nil {
			t.Fatal(err)
		}
	}
}
