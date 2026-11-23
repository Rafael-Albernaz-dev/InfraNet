//go:build l06measure

package ipc

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPPPoEMeasure(t *testing.T) {
	t.Parallel()
	var n, tick atomic.Int32
	j := newPPJourney(t, sshfixture.Config{PPPoE: func() string { return sshfixture.PPPoETranscript(int(n.Load()), "7.26", int(tick.Add(1))) }})
	path := filepath.Join(j.root, "state", "companies", j.client.profile+".db")
	db, e := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	maxFrame := 0
	records, reference := collectMeasureSeries(t, j, &n, path, &maxFrame)
	var stored int
	if db.QueryRow("SELECT count(*) FROM pppoe_observations").Scan(&stored) != nil || stored != 2 {
		t.Fatal("hidden history", stored)
	}
	cur := j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK)
	at := time.Now()
	comp := j.call("pppoe.compare", equipment.PPInput{DeviceID: j.device, BaseID: reference, TargetID: cur.Data.PPPoE.Current.ID}, foundation.OK)
	checkMeasureFrame(t, comp, &maxFrame)
	compareMs := float64(time.Since(at).Microseconds()) / 1000
	// Read actual own-process RSS high water and report scope, never data values.
	status, _ := os.ReadFile("/proc/self/status")
	rss := ""
	for _, line := range strings.Split(string(status), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			rss = line
		}
	}
	out := map[string]any{
		"scope": "synthetic real Unix IPC/SQLite/SSH; not firmware or 4GB acceptance", "go": runtime.Version(),
		"cpus": runtime.NumCPU(), "records": records, "max_frame_bytes": maxFrame,
		"comparison_ms": compareMs, "retained_observations": stored, "rss_high_water": rss,
		"root_cleanup": "t.TempDir after owned peer/server shutdown", "status": "PASS",
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	if dir := os.Getenv("L06_MEASURE_DIR"); dir != "" {
		if e := os.WriteFile(filepath.Join(dir, "measure-data.json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Log(string(b))
	_ = context.Background()
}

// A barrier at the real store port proves overlap, without replacing SQLite or
// the implementation being measured. Its controlled wait is included in timings.
type ppMeasuredStore struct {
	equipment.Store
	equipment.PPStore
	entered, release chan struct{}
	gate             atomic.Bool
}

func (s *ppMeasuredStore) PPPage(ctx context.Context, company string, in equipment.PPInput) (equipment.PPView, equipment.Code) {
	if s.gate.CompareAndSwap(true, false) {
		close(s.entered)
		select {
		case <-s.release:
		case <-ctx.Done():
			return equipment.PPView{}, equipment.Unavailable
		}
	}
	return s.PPStore.PPPage(ctx, company, in)
}

type ppMeasuredRemote struct {
	routerssh.Adapter
	returned chan error
}

func (r *ppMeasuredRemote) CollectPPPoE(ctx context.Context, d equipment.Device, user, secret string, check func() equipment.Code) (*equipment.PPObservation, equipment.Code) {
	o, c := r.Adapter.CollectPPPoE(ctx, d, user, secret, check)
	r.returned <- ctx.Err()
	return o, c
}

func TestPPPoEMeasureTwoJobs(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{}, 2)
	hold <- struct{}{}
	hold <- struct{}{}
	var tick atomic.Int32
	cfg := sshfixture.Config{Hold: hold, PPPoE: func() string { return sshfixture.PPPoETranscript(1000, "7.26", int(tick.Add(1))) }}
	j := newPPJourney(t, cfg)
	a := j.collect(uuid.NewString())
	j.call("pppoe.reference-save", equipment.PPInput{DeviceID: j.device, ObservationID: a.ID, ReferenceID: uuid.NewString(), Operation: uuid.NewString()}, foundation.OK)
	b := j.collect(uuid.NewString())
	defer close(hold)
	peer2, second, third, measured, remote := setupTwoJobsMeasuredFixture(t, j, cfg)
	one := j.call("pppoe.collect-start", equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString()}, foundation.OK).Data.PPPoE.Job.ID
	two := j.call("pppoe.collect-start", equipment.PPInput{DeviceID: second, Revision: 2, Operation: uuid.NewString()}, foundation.OK).Data.PPPoE.Job.ID
	j.call("pppoe.collect-start", equipment.PPInput{DeviceID: third, Revision: 2, Operation: uuid.NewString()}, foundation.Busy)
	deadline := time.Now().Add(3 * time.Second)
	for (j.peer.Commands.Load() < 3 || peer2.Commands.Load() < 1) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if j.peer.Commands.Load() != 3 || peer2.Commands.Load() != 1 {
		t.Fatal("two-job command barriers")
	}
	pollStart := time.Now()
	j.call("pppoe.collect-status", equipment.PPInput{JobID: one}, foundation.OK)
	j.call("pppoe.collect-status", equipment.PPInput{JobID: two}, foundation.OK)
	pollMs := float64(time.Since(pollStart).Microseconds()) / 1000
	snapshotMs, comparisonMs := runMeasuredCompareOverlap(t, j, measured, a, b)
	revokeMs := assertMeasureLogoutCanceled(t, j, remote, b, second)
	out := map[string]any{
		"scope": "two owned SSH peers blocked; real IPC/SQLite, third BUSY; observer snapshot admitted during store " +
			"barrier in1000x1000 comparison (controlled barrier included in timings); owner logout cancels both SSH " +
			"adapters before cleanup; no late publish",
		"two_job_status_ms": pollMs, "observer_snapshot_ms": snapshotMs,
		"comparison_ms": comparisonMs, "logout_and_worker_cleanup_ms": revokeMs, "status": "PASS",
	}
	raw, _ := json.MarshalIndent(out, "", "  ")
	if dir := os.Getenv("L06_MEASURE_DIR"); dir != "" {
		if e := os.WriteFile(filepath.Join(dir, "two-jobs-data.json"), append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Log(string(raw))
}
