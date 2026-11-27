package pulse

import (
	"testing"
	"time"
)

func TestMaintenanceOfflineExcludedFromBurstsAndMarked(t *testing.T) {
	t0 := time.Date(2026, 11, 27, 14, 0, 0, 0, time.UTC)
	until := t0.Add(time.Hour)
	targets := []Target{
		{ID: "edge", Address: "192.0.2.1", Edge: true},
		{ID: "d1", Address: "192.0.2.11", MaintenanceUntil: until},
		{ID: "d2", Address: "192.0.2.12", MaintenanceUntil: until},
		{ID: "d3", Address: "192.0.2.13", MaintenanceUntil: until},
	}
	tr := NewTracker()
	tr.Sync(targets)
	for _, tg := range targets {
		tr.Record(tg, Reply, t0)
	}
	for step := 1; step <= 3; step++ {
		at := t0.Add(time.Duration(step) * 10 * time.Second)
		tr.Record(targets[0], Reply, at)
		for _, tg := range targets[1:] {
			tr.Record(tg, NoReply, at)
		}
	}
	snap := tr.Snapshot(t0.Add(35 * time.Second))
	if len(snap.Bursts) != 0 {
		t.Fatalf("maintenance outages must not open a burst: %+v", snap.Bursts)
	}
	for _, tg := range targets[1:] {
		st := snap.Devices[tg.ID]
		if st.State != Offline || !st.InMaintenance {
			t.Fatalf("%s = %+v, want OFFLINE with InMaintenance=true", tg.ID, st)
		}
	}
	after := tr.Snapshot(until.Add(time.Second))
	if after.Devices["d1"].InMaintenance {
		t.Fatal("maintenance flag must clear automatically after deadline")
	}
}
