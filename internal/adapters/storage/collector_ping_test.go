package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/pulse"
)

func TestCollectorPingTimeoutKeepsItsScheduledBucket(t *testing.T) {
	j := newJourneyWithCompany(t)
	ctx := context.Background()
	tx, err := j.st.unit.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	at := time.Unix(1009, 0)
	delayed := pulse.DeviceStatus{ScheduledAt: at, CheckedAt: at.Add(time.Second)}
	reply := pulse.DeviceStatus{ScheduledAt: at.Add(10 * time.Second), CheckedAt: at.Add(10 * time.Second)}
	reply.LastReply = reply.CheckedAt
	for _, sample := range []pulse.DeviceStatus{delayed, reply} {
		if err := saveCollectorPing(ctx, tx, "device", sample); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := tx.Query("SELECT at_bucket, success FROM collector_samples ORDER BY at_bucket")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for _, want := range [][2]int64{{1000, 0}, {1010, 1}} {
		var got [2]int64
		if !rows.Next() || rows.Scan(&got[0], &got[1]) != nil || got != want {
			t.Fatalf("bucket = %v, want %v", got, want)
		}
	}
	if rows.Next() || rows.Err() != nil {
		t.Fatal("unexpected additional ping bucket")
	}
}
