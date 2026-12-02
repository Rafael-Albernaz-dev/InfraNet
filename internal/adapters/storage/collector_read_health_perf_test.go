package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"infradesktop/internal/adapters/security"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

const insertBenchDeviceSQL = "INSERT INTO devices(id,name,address,role,transport,port,credential_id," +
	"fingerprint,trust_origin,revision,active) VALUES(?,?,?,'ap','ssh',22,?,'','',1,1)"

func openBenchHealthStore(b *testing.B) (*Store, string, equipment.PPTarget) {
	b.Helper()
	dir := b.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		b.Fatal(err)
	}
	st, err := Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { st.Close() })
	ctx := context.Background()
	uid := uint32(os.Getuid())
	svc := access.New(st, security.Crypto{}, time.Now, uid, "bench-act")
	regCmd := access.Command{Op: "access.register", Owner: "bench", Name: "bench", Password: "bench-password-123"}
	if _, code := svc.Handle(ctx, uid, regCmd); code != access.OK {
		b.Fatalf("register code=%s", code)
	}
	loginCmd := access.Command{Op: "access.login", Owner: "bench", Name: "bench", Password: "bench-password-123"}
	reg, code := svc.Handle(ctx, uid, loginCmd)
	if code != access.OK {
		b.Fatalf("login code=%s", code)
	}
	companyID := "11111111-1111-4111-8111-111111111111"
	if _, code = svc.Handle(ctx, uid, access.Command{
		Op: "company.create", Owner: "bench", Name: "Bench", Operation: companyID, Session: reg.Session, Activation: reg.Activation,
	}); code != access.OK {
		b.Fatalf("company.create code=%s", code)
	}
	if _, code = svc.Handle(ctx, uid, access.Command{
		Op: "company.select", Owner: "bench", Name: companyID, Session: reg.Session, Activation: reg.Activation,
	}); code != access.OK {
		b.Fatalf("company.select code=%s", code)
	}
	const credID, devID = "cred-bench-1", "dev-bench-root"
	if _, err := st.unit.ExecContext(ctx,
		"INSERT INTO credentials(id,alias,username,revision,envelope) VALUES(?,'bench','admin',1,X'01')",
		credID); err != nil {
		b.Fatal(err)
	}
	if _, err := st.unit.ExecContext(ctx, insertBenchDeviceSQL, devID, "ROOT", "10.0.0.1", credID); err != nil {
		b.Fatal(err)
	}
	target := equipment.PPTarget{
		Device:     equipment.Device{ID: devID, Name: "ROOT", Address: "10.0.0.1", Role: equipment.RoleAP},
		Credential: equipment.SealedCredential{Metadata: equipment.Credential{ID: credID, Revision: 1}},
	}
	return st, companyID, target
}

func seedRealDensity24h(t testing.TB, j *journey, credID string, end time.Time, deviceCount int) {
	t.Helper()
	ctx := context.Background()
	db := j.st.unit
	if _, err := db.ExecContext(ctx, "PRAGMA synchronous=OFF"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		// ignored: restore normal durability after synthetic bulk seed.
		_, _ = db.ExecContext(ctx, "PRAGMA synchronous=NORMAL")
	}()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	stamp := equipment.PPTime(end)
	start := end.Add(-24 * time.Hour).Unix()
	endUnix := end.Unix()

	for i := 0; i < deviceCount; i++ {
		id := fmt.Sprintf("dev-dense-%04d", i)
		addr := fmt.Sprintf("10.20.%d.%d", i/250, (i%250)+1)
		if _, err := tx.ExecContext(ctx, insertBenchDeviceSQL, id, fmt.Sprintf("AP-DENSE-%04d", i), addr, credID); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO device_presence(device_id,address,last_online_at,state,since,saved_at) VALUES(?,?,?,'ONLINE',?,?)",
			id, addr, stamp, stamp, endUnix); err != nil {
			t.Fatal(err)
		}
		const insState = "INSERT INTO collector_read_state(device_id,consecutive_failures,last_success_at,refused_cred_rev,refused_fault)" +
			" VALUES(?,0,?,0,'')"
		if _, err := tx.ExecContext(ctx, insState, id, stamp); err != nil {
			t.Fatal(err)
		}
	}
	seedRealDensitySeriesTx(t, ctx, tx, start, endUnix)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
}

func seedRealDensitySeriesTx(t testing.TB, ctx context.Context, tx *sql.Tx, start, endUnix int64) {
	t.Helper()
	const seedPing = `
		WITH RECURSIVE ts(t) AS (SELECT ? UNION ALL SELECT t + 10 FROM ts WHERE t + 10 < ?)
		INSERT OR IGNORE INTO collector_samples(kind,device_id,at_bucket,success)
		SELECT 'ping', d.id, ts.t, 1 FROM devices d CROSS JOIN ts WHERE d.id LIKE 'dev-dense-%'`
	if _, err := tx.ExecContext(ctx, seedPing, start, endUnix); err != nil {
		t.Fatal(err)
	}
	const seedMetric = `
		WITH RECURSIVE ts(t) AS (SELECT ? UNION ALL SELECT t + 60 FROM ts WHERE t + 60 < ?)
		INSERT OR IGNORE INTO collector_samples(kind,device_id,at_bucket,success)
		SELECT 'metric', d.id, ts.t, CASE WHEN ts.t = ? AND d.id = 'dev-dense-0000' THEN 0 ELSE 1 END
		FROM devices d CROSS JOIN ts WHERE d.id LIKE 'dev-dense-%'`
	if _, err := tx.ExecContext(ctx, seedMetric, start, endUnix, start+1800); err != nil {
		t.Fatal(err)
	}
	const seedAttempts = `
		WITH RECURSIVE ts(t) AS (SELECT ? UNION ALL SELECT t + 60 FROM ts WHERE t + 60 < ?)
		INSERT INTO collector_read_attempts(device_id,at_unix,success,fault,duration_ms,credential_rev)
		SELECT d.id, ts.t,
		       CASE WHEN ts.t = ? AND d.id = 'dev-dense-0000' THEN 0 ELSE 1 END,
		       CASE WHEN ts.t = ? AND d.id = 'dev-dense-0000' THEN 'timeout' ELSE '' END,
		       CASE WHEN d.id = 'dev-dense-0000' THEN 2400 ELSE 350 END, 1
		FROM devices d CROSS JOIN ts WHERE d.id LIKE 'dev-dense-%'`
	if _, err := tx.ExecContext(ctx, seedAttempts, start, endUnix, start+1800, start+1800); err != nil {
		t.Fatal(err)
	}
}

func TestReadCollectorHealth300DevicesRealDensity24h(t *testing.T) {
	j, target := ppStoreSetup(t)
	end := time.Date(2026, 12, 1, 12, 17, 30, 0, time.UTC)
	totalDevices := 300
	if raceDetectorEnabled {
		// Keep pure-Go SQLite bulk seeding fast under -race while still testing full 24h real cadence and concurrency.
		totalDevices = 15
	}
	seedRealDensity24h(t, j, target.Credential.Metadata.ID, end, totalDevices)

	t.Run("p95_budget", func(t *testing.T) {
		runRealDensityP95Subtest(t, j, end, totalDevices)
	})
	t.Run("concurrent_pulse_write_wait", func(t *testing.T) {
		runConcurrentPulseWriteSubtest(t, j, target, end)
	})
}

func runRealDensityP95Subtest(t *testing.T, j *journey, end time.Time, totalDevices int) {
	t.Helper()
	ctx := context.Background()
	// ignored: only slot counts are needed for expected totals.
	_, _, pingSlots := pulse.SampleCoverageSlots(end.Add(-24*time.Hour).Unix(), end.Unix(), 10)
	// ignored: only slot counts are needed for expected totals.
	_, _, metricSlots := pulse.SampleCoverageSlots(end.Add(-24*time.Hour).Unix(), end.Unix(), 60)
	wantPing := int64(totalDevices) * pingSlots
	wantMetric := int64(totalDevices) * metricSlots

	const runs = 5
	durations := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		t0 := time.Now()
		health, code := j.st.ReadCollectorHealth(ctx, companyX, end)
		elapsed := time.Since(t0)
		if code != equipment.OK || len(health.Devices) < totalDevices {
			t.Fatalf("run %d code=%s devices=%d", i, code, len(health.Devices))
		}
		if health.Ping24h.Expected != wantPing || health.Ping24h.Found != wantPing {
			t.Fatalf("unexpected ping coverage: %+v", health.Ping24h)
		}
		if health.Metric24h.Expected != wantMetric || health.Metric24h.Found != wantMetric || health.Metric24h.Successes != wantMetric-1 {
			t.Fatalf("unexpected metric coverage: %+v", health.Metric24h)
		}
		if health.SlowestMS != 2400 || health.SlowestDevice != "AP-DENSE-0000" {
			t.Fatalf("unexpected slowest: %dms %q", health.SlowestMS, health.SlowestDevice)
		}
		durations = append(durations, elapsed)
	}
	slices.Sort(durations)
	p50 := durations[len(durations)/2]
	p95 := durations[int(float64(len(durations))*0.95)-1]
	t.Logf("300 devices real 24h density ReadCollectorHealth p50=%s p95=%s max=%s", p50, p95, durations[len(durations)-1])
	if !raceDetectorEnabled && p95 > 750*time.Millisecond {
		t.Fatalf("p95=%s exceeds 750ms budget", p95)
	}
}

func runConcurrentPulseWriteSubtest(t *testing.T, j *journey, target equipment.PPTarget, end time.Time) {
	t.Helper()
	ctx := context.Background()
	warmAt := end.Add(30 * time.Second)
	warm := pulse.Reading{Started: warmAt.Add(-time.Second), At: warmAt, Identity: "AP-WARM"}
	if code := j.st.SavePulseReading(ctx, companyX, target, warm); code != equipment.OK {
		t.Fatalf("warmup SavePulseReading failed: %s", code)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if _, code := j.st.ReadCollectorHealth(ctx, companyX, end); code != equipment.OK {
					t.Errorf("concurrent ReadCollectorHealth failed: %s", code)
					return
				}
			}
		}
	}()

	time.Sleep(15 * time.Millisecond)

	const writes = 5
	var maxWrite time.Duration
	for i := 0; i < writes; i++ {
		at := end.Add(time.Duration(i+1) * time.Minute)
		reading := pulse.Reading{Started: at.Add(-time.Second), At: at, Identity: "AP-CONCURRENT"}
		t0 := time.Now()
		code := j.st.SavePulseReading(ctx, companyX, target, reading)
		elapsed := time.Since(t0)
		if code != equipment.OK {
			close(stop)
			wg.Wait()
			t.Fatalf("SavePulseReading %d failed: %s", i, code)
		}
		if elapsed > maxWrite {
			maxWrite = elapsed
		}
	}
	close(stop)
	wg.Wait()

	t.Logf("concurrent SavePulseReading max=%s while ReadCollectorHealth active", maxWrite)
	if !raceDetectorEnabled && maxWrite > 50*time.Millisecond {
		t.Fatalf("concurrent pulse write took %s > 50ms while ReadCollectorHealth ran", maxWrite)
	}
}

func TestPulseHistoryGCPrunesReadHealthRetention(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	oldAt := now.Add(-collectorSampleRetention - time.Hour)
	freshAt := now.Add(-time.Hour)

	for _, at := range []time.Time{oldAt, freshAt} {
		reading := pulse.Reading{Started: at.Add(-time.Second), At: at, Identity: "AP-GC"}
		if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
			if err := recordPulseReadSuccess(ctx, tx, target, reading); err != nil {
				return equipment.Unavailable
			}
			if err := saveCollectorSample(ctx, tx, collectorSample{"metric", target.Device.ID, at, 60, true}); err != nil {
				return equipment.Unavailable
			}
			return equipment.OK
		}); code != equipment.OK {
			t.Fatalf("seed at %s failed: %s", at, code)
		}
	}

	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		if err := pulseHistoryGC(ctx, tx, now); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("pulseHistoryGC failed: %s", code)
	}

	var attempts, buckets, hourly int
	if err := j.st.unit.QueryRow("SELECT COUNT(*) FROM collector_read_attempts").Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("expected 1 remaining attempt after GC, got %d (err=%v)", attempts, err)
	}
	if err := j.st.unit.QueryRow("SELECT COUNT(*) FROM collector_sample_buckets").Scan(&buckets); err != nil || buckets != 1 {
		t.Fatalf("expected 1 remaining sample bucket after GC, got %d (err=%v)", buckets, err)
	}
	if err := j.st.unit.QueryRow("SELECT COUNT(*) FROM collector_read_attempt_hourly").Scan(&hourly); err != nil || hourly != 1 {
		t.Fatalf("expected 1 remaining hourly attempt after GC, got %d (err=%v)", hourly, err)
	}
}

func seed2000RollupDensity24h(b *testing.B, st *Store, credID string, end time.Time) {
	b.Helper()
	ctx := context.Background()
	db := st.unit
	if _, err := db.ExecContext(ctx, "PRAGMA synchronous=OFF"); err != nil {
		b.Fatal(err)
	}
	defer func() {
		// ignored: restore normal durability after synthetic bulk seed.
		_, _ = db.ExecContext(ctx, "PRAGMA synchronous=NORMAL")
	}()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()

	stamp := equipment.PPTime(end)
	start := end.Add(-24 * time.Hour).Unix()
	endUnix := end.Unix()
	for i := 0; i < 2000; i++ {
		id := fmt.Sprintf("dev-2k-%04d", i)
		addr := fmt.Sprintf("10.30.%d.%d", i/250, (i%250)+1)
		if _, err := tx.ExecContext(ctx, insertBenchDeviceSQL, id, fmt.Sprintf("AP-2K-%04d", i), addr, credID); err != nil {
			b.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO device_presence(device_id,address,last_online_at,state,since,saved_at) VALUES(?,?,?,'ONLINE',?,?)",
			id, addr, stamp, stamp, endUnix); err != nil {
			b.Fatal(err)
		}
		const insState = "INSERT INTO collector_read_state(device_id,consecutive_failures,last_success_at,refused_cred_rev,refused_fault)" +
			" VALUES(?,0,?,0,'')"
		if _, err := tx.ExecContext(ctx, insState, id, stamp); err != nil {
			b.Fatal(err)
		}
	}
	seed2000RollupTablesTx(b, ctx, tx, start, endUnix)
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		b.Fatal(err)
	}
}

func seed2000RollupTablesTx(b *testing.B, ctx context.Context, tx *sql.Tx, start, endUnix int64) {
	b.Helper()
	const seedBuckets = `
		WITH RECURSIVE b(t) AS (SELECT ? UNION ALL SELECT t + 900 FROM b WHERE t + 900 < ?)
		INSERT OR IGNORE INTO collector_sample_buckets(kind,bucket,device_id,found,successes)
		SELECT 'ping', b.t, d.id, 90, 90 FROM devices d CROSS JOIN b WHERE d.id LIKE 'dev-2k-%'`
	if _, err := tx.ExecContext(ctx, seedBuckets, (start/900)*900, endUnix); err != nil {
		b.Fatal(err)
	}
	const seedMetricBuckets = `
		WITH RECURSIVE b(t) AS (SELECT ? UNION ALL SELECT t + 900 FROM b WHERE t + 900 < ?)
		INSERT OR IGNORE INTO collector_sample_buckets(kind,bucket,device_id,found,successes)
		SELECT 'metric', b.t, d.id, 15, 15 FROM devices d CROSS JOIN b WHERE d.id LIKE 'dev-2k-%'`
	if _, err := tx.ExecContext(ctx, seedMetricBuckets, (start/900)*900, endUnix); err != nil {
		b.Fatal(err)
	}
	const seedCohort = `
		INSERT OR IGNORE INTO collector_samples(kind,device_id,at_bucket,success)
		SELECT 'ping', id, ?, 1 FROM devices WHERE id LIKE 'dev-2k-%'
		UNION ALL
		SELECT 'metric', id, ?, 1 FROM devices WHERE id LIKE 'dev-2k-%'`
	if _, err := tx.ExecContext(ctx, seedCohort, start, start); err != nil {
		b.Fatal(err)
	}
	const seedHourly = `
		WITH RECURSIVE h(t) AS (SELECT ? UNION ALL SELECT t + 3600 FROM h WHERE t + 3600 < ?)
		INSERT OR IGNORE INTO collector_read_attempt_hourly(hour_bucket,device_id,max_duration_ms)
		SELECT h.t, d.id, 420 FROM devices d CROSS JOIN h WHERE d.id LIKE 'dev-2k-%'`
	if _, err := tx.ExecContext(ctx, seedHourly, (start/3600)*3600, endUnix); err != nil {
		b.Fatal(err)
	}
}

func BenchmarkReadCollectorHealth2000Devices(b *testing.B) {
	if os.Getenv("INFRADESKTOP_BENCH_2000") == "" {
		b.Skip("opt-in benchmark: set INFRADESKTOP_BENCH_2000=1")
	}
	st, companyID, target := openBenchHealthStore(b)
	ctx := context.Background()
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	seed2000RollupDensity24h(b, st, target.Credential.Metadata.ID, end)

	b.ResetTimer()
	durations := make([]time.Duration, 0, b.N)
	for i := 0; i < b.N; i++ {
		t0 := time.Now()
		health, code := st.ReadCollectorHealth(ctx, companyID, end)
		elapsed := time.Since(t0)
		if code != equipment.OK || len(health.Devices) < 2000 {
			b.Fatalf("ReadCollectorHealth code=%s devices=%d", code, len(health.Devices))
		}
		durations = append(durations, elapsed)
	}
	slices.Sort(durations)
	if len(durations) > 0 {
		p50 := durations[len(durations)/2]
		p95 := durations[max(0, int(float64(len(durations))*0.95)-1)]
		b.ReportMetric(float64(p50.Microseconds())/1000.0, "p50-ms")
		b.ReportMetric(float64(p95.Microseconds())/1000.0, "p95-ms")
	}
}

func BenchmarkRecordPulseReadSuccess(b *testing.B) {
	st, companyID, target := openBenchHealthStore(b)
	ctx := context.Background()
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	tx, err := st.unit.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	const seed = `
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 100000)
		INSERT INTO collector_read_attempts(device_id,at_unix,success,fault,duration_ms,credential_rev)
		SELECT ?, ? - i, 1, '', 250, 1 FROM n`
	if _, err := tx.ExecContext(ctx, seed, target.Device.ID, end.Unix()); err != nil {
		tx.Rollback()
		b.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		at := end.Add(time.Duration(i+1) * time.Second)
		reading := pulse.Reading{Started: at.Add(-200 * time.Millisecond), At: at}
		code := st.ppWrite(ctx, companyID, func(tx *sql.Tx) equipment.Code {
			if err := recordPulseReadSuccess(ctx, tx, target, reading); err != nil {
				return equipment.Unavailable
			}
			return equipment.OK
		})
		if code != equipment.OK {
			b.Fatalf("recordPulseReadSuccess code=%s", code)
		}
	}
}
