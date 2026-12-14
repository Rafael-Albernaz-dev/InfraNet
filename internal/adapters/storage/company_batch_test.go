package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
	"infradesktop/internal/modules/pulse"
)

func TestCollectionQueueExpiresAndCountsUnadmittedReading(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	state := delayCollectionFlush(j.st)
	writes := submitCollectionReadings(ctx, j.st, target, companyBatchLimit)
	waitForCollectionQueue(t, state, companyBatchLimit)

	admission, cancel := context.WithTimeout(ctx, 35*time.Millisecond)
	defer cancel()
	code := j.st.SavePulseReading(admission, companyX, target, testCollectionReading())
	if code != equipment.Unavailable || admission.Err() == nil || state.batch.discarded.Load() != 1 {
		t.Fatalf("full queue: code=%s deadline=%v discards=%d", code, admission.Err(), state.batch.discarded.Load())
	}
	waitForCollectionQueue(t, state, companyBatchLimit)
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}
	assertCollectionResults(t, writes, companyBatchLimit)
}

func TestClosingStoreCommitsQueuedCollectionBeforeReopening(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	state := delayCollectionFlush(j.st)
	producer, cancel := context.WithCancel(context.Background())
	defer cancel()
	writes := submitCollectionReadings(producer, j.st, target, 2)
	waitForCollectionQueue(t, state, 2)
	cancel()

	dir := j.st.dir
	if err := j.st.Close(); err != nil {
		t.Fatal(err)
	}
	assertCollectionResults(t, writes, 2)
	if _, code := j.st.MonitoringSeries(context.Background(), companyX, monitoring.SeriesInput{}); code != equipment.Changed {
		t.Fatalf("read after Close: %s", code)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	j.st = reopened
	assertCollectionCPU(t, j.st, target)
}

func TestSwitchingCompanyDrainsOldQueueAndInvalidatesInFlightRead(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	j.create(companyY, "Company Y", access.OK)
	state := delayCollectionFlush(j.st)
	writes := submitCollectionReadings(context.Background(), j.st, target, 1)
	waitForCollectionQueue(t, state, 1)

	ctx := context.Background()
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		if release != nil {
			close(release)
		}
	}()
	read := make(chan equipment.Code, 1)
	go func(ready <-chan struct{}) {
		_, code := readMonitoring(ctx, j.st, companyX, "", func(ctx context.Context, q monitoringQuery) (string, equipment.Code) {
			var id string
			err := q.QueryRowContext(ctx, "SELECT id FROM devices WHERE id=?", target.Device.ID).Scan(&id)
			close(started)
			<-ready
			if err != nil {
				return "", equipment.Unavailable
			}
			return id, equipment.OK
		})
		read <- code
	}(release)
	<-started
	j.selectCompany(companyY, access.OK)
	close(release)
	release = nil
	if got := <-read; got != equipment.Changed {
		t.Fatalf("in-flight read returned %s", got)
	}
	assertCollectionResults(t, writes, 1)
	j.selectCompany(companyX, access.OK)
	assertCollectionCPU(t, j.st, target)
}

func delayCollectionFlush(s *Store) *companyIO {
	state := s.activeIO.Load()
	state.batch.mu.Lock()
	// Reserve the worker slot so the lifecycle operation performs the first drain.
	state.batch.running = true
	state.batch.mu.Unlock()
	return state
}

func testCollectionReading() pulse.Reading {
	cpu := uint64(42)
	return pulse.Reading{At: time.Now().UTC().Add(-time.Minute), Health: &equipment.DeviceHealth{CPU: &cpu}}
}

func submitCollectionReadings(ctx context.Context, s *Store, target equipment.PPTarget, count int) <-chan equipment.Code {
	results := make(chan equipment.Code, count)
	reading := testCollectionReading()
	for range count {
		go func() { results <- s.SavePulseReading(ctx, companyX, target, reading) }()
	}
	return results
}

func waitForCollectionQueue(t *testing.T, state *companyIO, count int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		state.batch.mu.Lock()
		actual := len(state.batch.queued)
		state.batch.mu.Unlock()
		if actual == count {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("queue contains %d, want %d", actual, count)
		case <-tick.C:
		}
	}
}

func assertCollectionResults(t *testing.T, writes <-chan equipment.Code, count int) {
	t.Helper()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for range count {
		select {
		case code := <-writes:
			if code != equipment.OK {
				t.Fatalf("queued write returned %s", code)
			}
		case <-timeout.C:
			t.Fatal("queued write did not finish")
		}
	}
}

func assertCollectionCPU(t *testing.T, store *Store, target equipment.PPTarget) {
	t.Helper()
	// The read has a 450 ms budget; under -race with the whole package it may answer
	// Unavailable, which the screen retries on its next tick. Retry the same way here.
	deadline := time.Now().Add(5 * time.Second)
	for {
		series, code := store.MonitoringSeries(context.Background(), companyX, monitoring.SeriesInput{
			DeviceID: target.Device.ID, Kind: monitoring.KindCPU, Window: monitoring.Window1h,
		})
		if code == equipment.Unavailable && time.Now().Before(deadline) {
			continue
		}
		if code != equipment.OK || !aceite3AHasCPU(series, 42) {
			t.Fatalf("reopened series: code=%s points=%+v", code, series.Points)
		}
		return
	}
}
