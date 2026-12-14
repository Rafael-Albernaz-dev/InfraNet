package storage

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

const collectionLoadDevices = 2000

type collectionLoad struct {
	root, unit *Store
	targets    []equipment.PPTarget
	held       []time.Duration
	lockAt     time.Time
}

type collectionLoadSample struct {
	scheduled, started, done time.Time
	code                     equipment.Code
}

func TestCompanyReadingsSustainBurstAndRegularCadence(t *testing.T) {
	for _, mode := range []string{"local", "collector"} {
		t.Run(mode, func(t *testing.T) {
			load := setupCollectionLoad(t, mode)
			t.Run("burst", func(t *testing.T) {
				load.check(t, time.Now(), [][]equipment.PPTarget{load.targets}, 0)
			})
			t.Run("cadence", func(t *testing.T) {
				slots := make([][]equipment.PPTarget, pulse.ReadSlots)
				for _, target := range load.targets {
					slot := pulse.ReadSlot(target.Device.ID)
					slots[slot] = append(slots[slot], target)
				}
				load.check(t, time.Now().Add(time.Second), slots, 100*time.Millisecond)
			})
		})
	}
}

func setupCollectionLoad(t *testing.T, mode string) *collectionLoad {
	t.Helper()
	j, anchor := ppStoreSetup(t)
	count := collectionLoadDevices
	if raceDetectorEnabled {
		count = 200
	}
	targets := seedCollectionLoad(t, j, anchor, count)
	load := &collectionLoad{root: j.st, unit: j.st, targets: targets}
	if mode == "collector" {
		dir := j.st.dir
		if err := j.st.Close(); err != nil {
			t.Fatal(err)
		}
		root, err := OpenCollector(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		unit, err := root.OpenCollectionCompany(context.Background(), companyX)
		if err != nil {
			t.Fatal(err)
		}
		load.root, load.unit = root, unit
	}
	load.unit.checkpoint = load.recordLock
	return load
}

func seedCollectionLoad(t *testing.T, j *journey, anchor equipment.PPTarget, count int) []equipment.PPTarget {
	t.Helper()
	ctx := context.Background()
	tx, err := j.st.unit.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	const insert = `INSERT INTO devices(id,name,address,role,transport,port,credential_id,fingerprint,trust_origin,revision,active)
 VALUES(?,?,?,?,?,?,?,?,?,1,1)`
	statement, err := tx.PrepareContext(ctx, insert)
	if err != nil {
		t.Fatal(err)
	}
	defer statement.Close()
	targets := make([]equipment.PPTarget, 0, count)
	targets = append(targets, anchor)
	for i := range count - 1 {
		target := anchor
		target.Device.ID = fmt.Sprintf("burst-%04d", i)
		target.Device.Name = target.Device.ID
		target.Device.Address = fmt.Sprintf("192.0.%d.%d", 2+i/250, 1+i%250)
		d := target.Device
		if _, err := statement.ExecContext(ctx, d.ID, d.Name, d.Address, d.Role, d.Transport,
			d.Port, d.CredentialID, d.Fingerprint, ""); err != nil {
			t.Fatal(err)
		}
		target.Device.Revision = 1
		targets = append(targets, target)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return targets
}

func (load *collectionLoad) recordLock(phase string) {
	switch phase {
	case "pp-phase-lock-end":
		load.lockAt = time.Now()
	case "pp-phase-commit-end":
		load.held = append(load.held, time.Since(load.lockAt))
	}
}

func (load *collectionLoad) check(t *testing.T, start time.Time, slots [][]equipment.PPTarget, maxSaveP95 time.Duration) {
	t.Helper()
	batch := &load.unit.activeIO.Load().batch
	before := batch.discarded.Load()
	batch.mu.Lock()
	batch.durability = companyBatchDurability{}
	batch.mu.Unlock()
	batches := len(load.held)
	saved := load.countHealthSamples(t)
	count := len(load.targets)
	samples := make(chan collectionLoadSample, count)
	for i, targets := range slots {
		due := start.Add(time.Duration(i) * time.Second)
		time.Sleep(time.Until(due))
		for _, target := range targets {
			go load.collect(target, due, samples)
		}
	}
	times, failures, dispatch := collectionLoadTimings(samples, count)
	held := slices.Clone(load.held[batches:])
	discarded := batch.discarded.Load() - before
	if len(held) == 0 {
		t.Fatalf("no commits: attempts=%d failed=%d discarded=%d", len(times), failures, discarded)
	}
	batch.mu.Lock()
	durability := batch.durability
	batch.mu.Unlock()
	checkCollectionLoadResults(t, collectionLoadResult{
		times: times, held: held, failures: failures, discarded: discarded, durability: durability, dispatch: dispatch,
	}, maxSaveP95)
	if writes := load.countHealthSamples(t) - saved; writes != count {
		t.Errorf("persisted %d CPU samples, want %d", writes, count)
	}
}

func (load *collectionLoad) countHealthSamples(t *testing.T) int {
	t.Helper()
	var samples int
	err := load.unit.unit.QueryRow("SELECT COALESCE(sum(cpu_n),0) FROM monitoring_device_buckets").Scan(&samples)
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

type collectionLoadResult struct {
	times, held []time.Duration
	failures    int
	discarded   uint64
	durability  companyBatchDurability
	dispatch    time.Duration
}

func checkCollectionLoadResults(t *testing.T, result collectionLoadResult, maxSaveP95 time.Duration) {
	t.Helper()
	slices.Sort(result.held)
	p95, maxCall := collectionP95(result.times), result.times[len(result.times)-1]
	lockP95, lockMax := collectionP95(result.held), result.held[len(result.held)-1]
	t.Logf("attempts=%d failed=%d discarded=%d dispatch_max=%s save_p95=%s save_max=%s lock_p95=%s lock_max=%s",
		len(result.times), result.failures, result.discarded, result.dispatch, p95, maxCall, lockP95, lockMax)
	t.Logf("commits=%d uncommitted_peak=%d uncommitted_age_max=%s",
		len(result.held), result.durability.maxPending, result.durability.maxPendingAge)
	if result.failures != 0 || result.discarded != 0 {
		t.Errorf("lost %d readings with %d admission discards", result.failures, result.discarded)
	}
	if raceDetectorEnabled {
		return
	}
	if maxCall > 500*time.Millisecond || lockP95 > 50*time.Millisecond {
		t.Errorf("SavePulseReading max=%s (limit 500ms), writer p95=%s (limit 50ms)", maxCall, lockP95)
	}
	if maxSaveP95 > 0 && p95 > maxSaveP95 {
		t.Errorf("SavePulseReading p95=%s exceeds cadence limit %s", p95, maxSaveP95)
	}
}

func (load *collectionLoad) collect(target equipment.PPTarget, due time.Time, samples chan<- collectionLoadSample) {
	cpu := uint64(42)
	reading := pulse.Reading{At: due, Health: &equipment.DeviceHealth{CPU: &cpu}}
	start := time.Now()
	code := load.root.SavePulseReading(context.Background(), companyX, target, reading)
	samples <- collectionLoadSample{due, start, time.Now(), code}
}

func collectionLoadTimings(samples <-chan collectionLoadSample, count int) ([]time.Duration, int, time.Duration) {
	times := make([]time.Duration, 0, count)
	var failures int
	var dispatch time.Duration
	for range count {
		sample := <-samples
		times = append(times, sample.done.Sub(sample.started))
		if sample.code != equipment.OK {
			failures++
		}
		dispatch = max(dispatch, sample.started.Sub(sample.scheduled))
	}
	slices.Sort(times)
	return times, failures, dispatch
}

func collectionP95(data []time.Duration) time.Duration {
	return data[(95*len(data)+99)/100-1]
}
