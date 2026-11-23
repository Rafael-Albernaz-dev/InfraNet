//go:build l06measure

package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
)

func sizeOfMeasureFile(path string) int64 {
	st, e := os.Stat(path)
	if e != nil {
		return 0
	}
	return st.Size()
}

func checkMeasureFrame(t *testing.T, r Response, maxFrame *int) {
	t.Helper()
	b, _ := json.Marshal(r)
	if len(b) > *maxFrame {
		*maxFrame = len(b)
	}
	if len(b) > 48*1024 {
		t.Fatal("frame budget", len(b))
	}
}

func pollMeasureCollection(t *testing.T, j *ppJourney, job string, maxFrame *int) (Response, time.Duration, int) {
	t.Helper()
	var r Response
	var pollMax time.Duration
	polls := 0
	deadline := time.Now().Add(equipment.QueryBudget + time.Second)
	for time.Now().Before(deadline) {
		at := time.Now()
		r = j.call("pppoe.collect-status", equipment.PPInput{JobID: job}, foundation.OK)
		if lat := time.Since(at); lat > pollMax {
			pollMax = lat
		}
		polls++
		checkMeasureFrame(t, r, maxFrame)
		if r.Data.PPPoE.Job.State != "RUNNING" {
			return r, pollMax, polls
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("bounded job did not terminate")
	return r, pollMax, polls
}

func collectMeasureRecord(t *testing.T, j *ppJourney, path string, count int, maxFrame *int) map[string]any {
	t.Helper()
	start := time.Now()
	r := j.call("pppoe.collect-start", equipment.PPInput{
		DeviceID: j.device, Revision: 2, Operation: uuid.NewString(),
	}, foundation.OK)
	checkMeasureFrame(t, r, maxFrame)
	r, pollMax, polls := pollMeasureCollection(t, j, r.Data.PPPoE.Job.ID, maxFrame)
	elapsed := time.Since(start)
	cur := j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK)
	checkMeasureFrame(t, cur, maxFrame)
	if count > equipment.PPMaxRows &&
		(r.Data.PPPoE.Job.Code != equipment.Limit || cur.Data.PPPoE.Attempt.Quality.Status != "limited") {
		t.Fatal("large collection not limited", count, r)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	rec := map[string]any{
		"requested_rows": count,
		"job_code":       r.Data.PPPoE.Job.Code,
		"quality":        cur.Data.PPPoE.Attempt.Quality,
		"elapsed_ms":     float64(elapsed.Microseconds()) / 1000,
		"poll_max_ms":    float64(pollMax.Microseconds()) / 1000,
		"polls":          polls,
		"db_bytes":       sizeOfMeasureFile(path),
		"wal_bytes":      sizeOfMeasureFile(path + "-wal"),
		"heap_alloc":     m.HeapAlloc,
		"heap_sys":       m.HeapSys,
	}
	if cur.Data.PPPoE.Current != nil {
		rec["retained_count"] = cur.Data.PPPoE.Current.Count
		rec["payload_bytes"] = cur.Data.PPPoE.Current.Bytes
		in := equipment.PPInput{DeviceID: j.device, ObservationID: cur.Data.PPPoE.Current.ID}
		at := time.Now()
		page := j.call("pppoe.sessions-list", in, foundation.OK)
		checkMeasureFrame(t, page, maxFrame)
		rec["first_page_ms"] = float64(time.Since(at).Microseconds()) / 1000
	}
	return rec
}

func setupTwoJobsMeasuredFixture(
	t *testing.T, j *ppJourney, cfg sshfixture.Config,
) (*sshfixture.Server, string, string, *ppMeasuredStore, *ppMeasuredRemote) {
	t.Helper()
	peer2, e := sshfixture.Start(cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { peer2.Close() })
	second, third := uuid.NewString(), uuid.NewString()
	if c := j.store.UpdateEquipment(context.Background(), j.client.profile, func(s *equipment.State) equipment.Code {
		d := s.Devices[0]
		d.ID, d.Port, d.Fingerprint = second, peer2.Port(), peer2.Fingerprint()
		s.Devices = append(s.Devices, d)
		d.ID, d.Port = third, 1
		s.Devices = append(s.Devices, d)
		return equipment.OK
	}); c != equipment.OK {
		t.Fatal(c)
	}
	j.svc.Close() // Setup's idle service; no running work is cancelled here.
	measured := &ppMeasuredStore{Store: j.store, PPStore: j.store, entered: make(chan struct{}), release: make(chan struct{})}
	remote := &ppMeasuredRemote{returned: make(chan error, 2)}
	keyFn := func() ([]byte, error) { return bytes.Repeat([]byte{8}, 32), nil }
	j.svc = equipment.New(j.auth, measured, vault.New(keyFn), remote, testEquipmentIDs{}, time.Now)
	AttachEquipment(j.server, j.svc)
	return peer2, second, third, measured, remote
}

func startMeasuredCompareObserver(t *testing.T, j *ppJourney) *AccountClient {
	t.Helper()
	observerDir := filepath.Join(j.root, "observer")
	if e := os.Mkdir(observerDir, 0700); e != nil {
		t.Fatal(e)
	}
	observer := NewAccountClient(filepath.Join(j.root, "runtime"), observerDir, uint32(os.Getuid()))
	r := observer.Call(context.Background(), Request{
		Op: "access.login", Name: "synthetic", Password: "synthetic PPPoE password",
	})
	if r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	return observer
}

func runMeasuredCompareOverlap(
	t *testing.T, j *ppJourney, measured *ppMeasuredStore, a, b *equipment.PPObservation,
) (float64, float64) {
	t.Helper()
	observer := startMeasuredCompareObserver(t, j)
	measured.gate.Store(true)
	done := make(chan Response, 1)
	at := time.Now()
	go func() {
		done <- j.client.Call(context.Background(), Request{
			Op: "pppoe.compare", ExpectedProfile: j.client.profile, ExpectedActivation: j.client.activation,
			PPPoE: &equipment.PPInput{DeviceID: j.device, BaseID: a.ID, TargetID: b.ID},
		})
	}()
	select {
	case <-measured.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("compare did not enter real store")
	}
	snapshotStart := time.Now()
	snapshotDone := make(chan Response, 1)
	go func() { snapshotDone <- observer.Call(context.Background(), Request{Op: "access.snapshot"}) }()
	overlap := awaitMeasureServerConnections(j, 2)
	close(measured.release)
	if !overlap {
		t.Fatal("snapshot never overlapped comparison lease")
	}
	snapshot := <-snapshotDone
	snapshotMs := float64(time.Since(snapshotStart).Microseconds()) / 1000
	if snapshot.Code != foundation.OK {
		t.Fatal("status blocked", snapshot.Code)
	}
	if comparison := <-done; comparison.Code != foundation.OK {
		t.Fatal("comparison under load", comparison.Code)
	}
	return snapshotMs, float64(time.Since(at).Microseconds()) / 1000
}

func awaitMeasureServerConnections(j *ppJourney, want int) bool {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j.server.mu.Lock()
		n := len(j.server.connections)
		j.server.mu.Unlock()
		if n >= want {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

func assertMeasureLogoutCanceled(
	t *testing.T, j *ppJourney, remote *ppMeasuredRemote, b *equipment.PPObservation, second string,
) float64 {
	t.Helper()
	revokeStart := time.Now()
	if r := j.client.Call(context.Background(), Request{Op: "access.logout"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	// Hold remains blocked and Close has not run: cancellation must be caused by
	// the real logout/authorization watcher, not cleanup or a successful fixture.
	for i := 0; i < 2; i++ {
		select {
		case err := <-remote.returned:
			if err != context.Canceled {
				t.Fatal("logout did not cancel remote", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("logout left worker alive")
		}
	}
	revokeMs := float64(time.Since(revokeStart).Microseconds()) / 1000
	cur, c := j.store.PPCurrent(context.Background(), b.Provenance.Company, j.device)
	if c != equipment.OK || cur.Current.ID != b.ID {
		t.Fatal("revocation replaced last good", c)
	}
	other, c := j.store.PPCurrent(context.Background(), b.Provenance.Company, second)
	if c != equipment.OK || other.Current != nil {
		t.Fatal("late result published", c)
	}
	return revokeMs
}

func collectMeasureSeries(
	t *testing.T, j *ppJourney, n *atomic.Int32, path string, maxFrame *int,
) ([]map[string]any, string) {
	t.Helper()
	var records []map[string]any
	var reference string
	for _, count := range []int{0, 16, 128, 1000, 2047, 2048, 2049, 10000, 50000} {
		n.Store(int32(count))
		records = append(records, collectMeasureRecord(t, j, path, count, maxFrame))
		if count == 128 {
			cur := j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK)
			reference = cur.Data.PPPoE.Current.ID
			j.call("pppoe.reference-save", equipment.PPInput{
				DeviceID: j.device, ObservationID: reference,
				ReferenceID: uuid.NewString(), Operation: uuid.NewString(),
			}, foundation.OK)
		}
	}
	// Ten replacements retain precisely one current plus the explicit reference.
	n.Store(16)
	for i := 0; i < 10; i++ {
		collectMeasureRecord(t, j, path, 16, maxFrame)
	}
	return records, reference
}
