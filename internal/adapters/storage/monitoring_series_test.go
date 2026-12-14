package storage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

func i64p(v int64) *int64     { return &v }
func f64p(v float64) *float64 { return &v }

func runTestSeriesGC(t *testing.T, j *journey, at time.Time) {
	t.Helper()
	code := j.st.ppWrite(context.Background(), companyX, func(tx *sql.Tx) equipment.Code {
		if err := monitoringSeriesGC(context.Background(), tx, at); err != nil {
			t.Fatal(err)
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatalf("gc failed: %s", code)
	}
}

func countDeviceBuckets(j *journey, devID string, res int) int {
	var n int
	const q = "SELECT count(*) FROM monitoring_device_buckets WHERE device_id=? AND resolution=?"
	_ = j.st.unit.QueryRow(q, devID, res).Scan(&n)
	return n
}

func assertCPUExactPoint(t *testing.T, res monitoring.SeriesResult, code equipment.Code, wantMin, wantAvg, wantMax float64) {
	t.Helper()
	if code != equipment.OK || len(res.Points) != 1 {
		t.Fatalf("query failed: code=%s len=%d", code, len(res.Points))
	}
	p := res.Points[0]
	if p.Min == nil || p.Avg == nil || p.Max == nil ||
		*p.Min != wantMin || math.Abs(*p.Avg-wantAvg) > 0.01 || *p.Max != wantMax {
		t.Fatalf("distorted point: min=%v avg=%v max=%v", p.Min, p.Avg, p.Max)
	}
}

func TestMonitoringSeriesCompactionNoDistortion(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	prevNow := monitoringNow
	defer func() { monitoringNow = prevNow }()

	t0 := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	cpus := []int64{200, 400, 600, 800, 500}
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		if err := upsertPingBucket(ctx, tx, target.Device.ID, t0, f64p(2.5), true); err != nil {
			t.Fatal(err)
		}
		for i, c := range cpus {
			at := t0.Add(time.Duration(i) * time.Minute)
			s := HealthSample{CPUX10: i64p(c), TempX10: i64p(500 + int64(i)*10)}
			if err := upsertHealthBucket(ctx, tx, target.Device.ID, 60, bucketFloor(at, 60), s); err != nil {
				t.Fatal(err)
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("seed write failed: %s", code)
	}

	runTestSeriesGC(t, j, t0.Add(2*time.Hour))
	if countDeviceBuckets(j, target.Device.ID, 10) != 0 || countDeviceBuckets(j, target.Device.ID, 60) != 5 {
		t.Fatal("after 2h want n10=0 n60=5")
	}

	t2 := t0.Add(49 * time.Hour)
	runTestSeriesGC(t, j, t2)
	if countDeviceBuckets(j, target.Device.ID, 60) != 0 || countDeviceBuckets(j, target.Device.ID, 300) != 1 {
		t.Fatal("after 49h want n60=0 n300=1")
	}
	monitoringNow = func() time.Time { return t2 }
	res7d, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindCPU, Window: monitoring.Window7d,
	})
	assertCPUExactPoint(t, res7d, code, 20.0, 50.0, 80.0)

	voltRes, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindVolt, Window: monitoring.Window7d,
	})
	if code != equipment.OK || (len(voltRes.Points) > 0 && voltRes.Points[0].Avg != nil) {
		t.Fatalf("absent voltage must stay nil: code=%s pts=%+v", code, voltRes.Points)
	}

	t3 := t0.Add(8 * 24 * time.Hour)
	runTestSeriesGC(t, j, t3)
	if countDeviceBuckets(j, target.Device.ID, 300) != 0 || countDeviceBuckets(j, target.Device.ID, 3600) != 1 {
		t.Fatal("after 8d want n300=0 n3600=1")
	}
	monitoringNow = func() time.Time { return t3 }
	res30d, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindCPU, Window: monitoring.Window30d,
	})
	assertCPUExactPoint(t, res30d, code, 20.0, 50.0, 80.0)

	runTestSeriesGC(t, j, t0.Add(31*24*time.Hour))
	if countDeviceBuckets(j, target.Device.ID, 3600) != 0 {
		t.Fatal("after 31d want n3600=0")
	}
}

func TestMonitoringSeriesQuotaPruneNeverFailsCollection(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	prevLimit := monitoringSeriesBytesLimit
	monitoringSeriesBytesLimit = 10 * estDeviceBucketBytes
	defer func() { monitoringSeriesBytesLimit = prevLimit }()

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		for i := 0; i < 20; i++ {
			at := t0.Add(time.Duration(i) * time.Minute)
			w := sessionBucketWrite{deviceID: target.Device.ID, resolution: 60, bucket: bucketFloor(at, 60), online: 100 + i}
			if err := upsertSessionBucket(ctx, tx, w); err != nil {
				t.Fatal(err)
			}
		}
		if err := monitoringSeriesGC(ctx, tx, t0.Add(20*time.Minute)); err != nil {
			t.Fatalf("GC must not fail on quota: %v", err)
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("write failed: %s", code)
	}

	var count, evCount int
	_ = j.st.unit.QueryRow("SELECT count(*) FROM monitoring_device_buckets WHERE device_id=?", target.Device.ID).Scan(&count)
	if count > 10 {
		t.Fatalf("expected oldest buckets pruned to <=10, got %d", count)
	}
	var prunedAt, oldestKept int64
	const limQ = "SELECT pruned_at, oldest_kept FROM monitoring_series_limits WHERE singleton=1"
	_ = j.st.unit.QueryRow(limQ).Scan(&prunedAt, &oldestKept)
	if prunedAt == 0 || oldestKept == 0 {
		t.Fatalf("expected monitoring_series_limits updated, got prunedAt=%d oldestKept=%d", prunedAt, oldestKept)
	}
	const evQ = "SELECT count(*) FROM events WHERE kind='STORAGE_LIMIT' AND device_id='' AND subject='limite de armazenamento'"
	_ = j.st.unit.QueryRow(evQ).Scan(&evCount)
	if evCount != 1 {
		t.Fatalf("expected 1 STORAGE_LIMIT event, got %d", evCount)
	}
}

func TestMonitoringSeriesLogAnalysis(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC)
	prevNow := monitoringNow
	monitoringNow = func() time.Time { return now }
	defer func() { monitoringNow = prevNow }()

	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		for i := 0; i < 6; i++ {
			at := equipment.PPTime(now.Add(-time.Duration(i) * time.Minute))
			_, err := tx.ExecContext(ctx,
				`INSERT INTO device_log_lines(device_id, at, last_at, topics, category, severity, event, message, repeat)
				 VALUES(?,?,?,?,?,?,?,?,1)`,
				target.Device.ID, at, at, "system,error", "security", "error", "login_failure",
				"login failure for user admin from 192.0.2.77 via ssh")
			if err != nil {
				t.Fatal(err)
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("seed logs failed: %s", code)
	}
	res, code := j.st.MonitoringLogAnalysis(ctx, companyX, target.Device.ID, "24h")
	if code != equipment.OK || len(res.LoginFailures) != 1 || res.LoginFailures[0].Count24h != 6 {
		t.Fatalf("unexpected log analysis: code=%s fail=%+v", code, res.LoginFailures)
	}
	if len(res.Peaks) == 0 || len(res.Recurrences) == 0 {
		t.Fatalf("expected peaks and recurrences, got peaks=%d rec=%d", len(res.Peaks), len(res.Recurrences))
	}
}

func TestMonitoringSeriesUnsupportedAPFamily(t *testing.T) {
	j, _ := ppStoreSetup(t)
	ctx := context.Background()
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO devices(id, name, address, port, transport, revision, active, fingerprint, trust_origin, role)
			 VALUES('ap-airos', 'AP-AIROS', '192.0.2.90', 22, 'ssh', 1, 1, 'fp', 'manual', 'ap')`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO radio_profiles(device_id, body) VALUES('ap-airos', '{"family":"airos-v6"}')`)
		if err != nil {
			t.Fatal(err)
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("insert ap-airos failed: %s", code)
	}
	apSeries, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: "ap-airos", Kind: monitoring.KindAPSignal, Window: monitoring.Window24h,
	})
	if code != equipment.OK || apSeries.Supported || apSeries.UnsupportedReason == "" {
		t.Fatalf("expected unsupported AP series, got %+v code=%s", apSeries, code)
	}
}

func assertPingStats(t *testing.T, pts []monitoring.BucketPoint, wantLen, wantTotal int, wantFirstAvg float64) {
	t.Helper()
	if len(pts) != wantLen {
		t.Fatalf("ping pts len=%d want=%d", len(pts), wantLen)
	}
	p0 := pts[0]
	if p0.Avg == nil || math.Abs(*p0.Avg-wantFirstAvg) > 0.01 {
		t.Fatalf("bucket 0 avg=%v want=%.1f", p0.Avg, wantFirstAvg)
	}
	total := 0
	for _, p := range pts {
		total += p.Samples
	}
	if total != wantTotal {
		t.Fatalf("total reply samples=%d want=%d", total, wantTotal)
	}
}

func TestMonitoringSeriesPingNoDoubleCount(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	prevNow := monitoringNow
	defer func() { monitoringNow = prevNow }()

	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	rtts := []*float64{f64p(10.0), f64p(20.0), f64p(30.0), nil, f64p(40.0), f64p(50.0)}
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		for i, rtt := range rtts {
			at := t0.Add(time.Duration(i*10) * time.Second)
			if err := upsertPingBucket(ctx, tx, target.Device.ID, at, rtt, rtt != nil); err != nil {
				t.Fatal(err)
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("seed ping failed: %s", code)
	}

	monitoringNow = func() time.Time { return t0.Add(time.Minute) }
	res1h, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindLatency, Window: monitoring.Window1h,
	})
	if code != equipment.OK {
		t.Fatalf("1h ping failed: %s", code)
	}
	assertPingStats(t, res1h.Points, 6, 5, 10.0)
	if res1h.Points[0].Samples != 1 {
		t.Fatalf("bucket :00 double-counted: samples=%d", res1h.Points[0].Samples)
	}
	res24h, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindLatency, Window: monitoring.Window24h,
	})
	if code != equipment.OK {
		t.Fatalf("24h ping failed: %s", code)
	}
	assertPingStats(t, res24h.Points, 1, 5, 30.0)
}

func TestMonitoringSeriesBackfillTimingAndDiskBudget(t *testing.T) {
	j, _ := ppStoreSetup(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Hour)
	seedLegacyPoints(t, j, now)

	start := time.Now()
	const backfillHourly = `INSERT OR IGNORE INTO monitoring_device_buckets (
 device_id, resolution, bucket, gap, drop_seen,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n,
 cpu_min_x10, cpu_sum_x10, cpu_max_x10, cpu_n
)
SELECT device_id, resolution, bucket, gap, drop_seen,
 min_online, last_online, max_online, last_online, 1,
 CAST(ROUND(json_extract(health_json,'$.cpu')*10) AS INTEGER),
 CAST(ROUND(json_extract(health_json,'$.cpu')*10) AS INTEGER),
 CAST(ROUND(json_extract(health_json,'$.cpu')*10) AS INTEGER), 1
FROM device_monitoring_points
WHERE resolution = 3600 AND bucket >= CAST(strftime('%s','now') AS INTEGER) - 604800`
	const backfillMinute = `INSERT OR IGNORE INTO monitoring_device_buckets (
 device_id, resolution, bucket, gap, drop_seen,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n,
 cpu_min_x10, cpu_sum_x10, cpu_max_x10, cpu_n
)
SELECT device_id, resolution, bucket, gap, drop_seen,
 min_online, last_online, max_online, last_online, 1,
 CAST(ROUND(json_extract(health_json,'$.cpu')*10) AS INTEGER),
 CAST(ROUND(json_extract(health_json,'$.cpu')*10) AS INTEGER),
 CAST(ROUND(json_extract(health_json,'$.cpu')*10) AS INTEGER), 1
FROM device_monitoring_points
WHERE resolution = 60 AND bucket >= CAST(strftime('%s','now') AS INTEGER) - 172800
ORDER BY bucket DESC LIMIT 250000`
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		if _, err := tx.ExecContext(ctx, backfillHourly); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, backfillMinute); err != nil {
			t.Fatal(err)
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("backfill failed: %s", code)
	}
	elapsed := time.Since(start)
	var rowsHour, rowsMin int
	var pageCount, pageSize int64
	_ = j.st.unit.QueryRow("SELECT count(*) FROM monitoring_device_buckets WHERE resolution=3600").Scan(&rowsHour)
	_ = j.st.unit.QueryRow("SELECT count(*) FROM monitoring_device_buckets WHERE resolution=60").Scan(&rowsMin)
	_ = j.st.unit.QueryRow("PRAGMA page_count").Scan(&pageCount)
	_ = j.st.unit.QueryRow("PRAGMA page_size").Scan(&pageSize)
	t.Logf("METRIC backfill_241200=%s hourly=%d minute=%d db_bytes=%d", elapsed, rowsHour, rowsMin, pageCount*pageSize)
	if elapsed > 10*time.Second {
		t.Fatalf("backfill exceeded 10s ceiling: %s", elapsed)
	}
	if rowsHour != 150*168 {
		t.Fatalf("expected all %d hourly points preserved, got %d", 150*168, rowsHour)
	}
	verifyBackfillNonOverlap(t, j, "dev-vol-000")
}

func verifyBackfillNonOverlap(t *testing.T, j *journey, devID string) {
	t.Helper()
	ctx := context.Background()
	res7d, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: devID, Kind: monitoring.KindCPU, Window: monitoring.Window7d,
	})
	if code != equipment.OK || len(res7d.Points) < 150 {
		t.Fatalf("7d must include backfilled hourly points: code=%s len=%d", code, len(res7d.Points))
	}
	res30d, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: devID, Kind: monitoring.KindCPU, Window: monitoring.Window30d,
	})
	if code != equipment.OK || len(res30d.Points) < 160 {
		t.Fatalf("30d query failed: code=%s len=%d", code, len(res30d.Points))
	}
	// Each hour in last 24h has 60 minute rows (samples=60), never 61 (no double-counting with 3600s).
	for _, p := range res30d.Points {
		if p.Samples > 60 {
			t.Fatalf("30d double-counted hour %d: samples=%d", p.At, p.Samples)
		}
	}
}

func seedLegacyPoints(t *testing.T, j *journey, now time.Time) {
	t.Helper()
	ctx := context.Background()
	const insDev = `INSERT OR IGNORE INTO devices
 (id, name, address, port, transport, revision, active, fingerprint, trust_origin, role)
 VALUES(?, ?, ?, 22, 'ssh', 1, 1, 'fp', 'manual', 'ap')`
	const insPt = `INSERT OR IGNORE INTO device_monitoring_points
 (device_id, bucket, resolution, first_at, last_at, session_at, min_online, max_online,
  last_online, health_json, health_at, gap, drop_seen, samples)
 VALUES(?, ?, ?, ?, ?, ?, 12, 18, 15,
  '{"cpu":24,"free_memory":60,"total_memory":100,"temperature":48,"voltage":24.1}', ?, 0, 0, 1)`
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		stmt, err := tx.PrepareContext(ctx, insPt)
		if err != nil {
			t.Fatal(err)
		}
		defer stmt.Close()
		for d := 0; d < 150; d++ {
			id := fmt.Sprintf("dev-vol-%03d", d)
			if _, err := tx.ExecContext(ctx, insDev, id, id, fmt.Sprintf("192.0.2.%d", (d%250)+1)); err != nil {
				t.Fatal(err)
			}
			for h := 0; h < 168; h++ {
				b := now.Add(-time.Duration(h) * time.Hour).Unix()
				if _, err := stmt.ExecContext(ctx, id, b, 3600, b, b, b, b); err != nil {
					t.Fatal(err)
				}
			}
			for m := 0; m < 1440; m++ {
				b := now.Add(-time.Duration(m) * time.Minute).Unix()
				if _, err := stmt.ExecContext(ctx, id, b, 60, b, b, b, b); err != nil {
					t.Fatal(err)
				}
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("seed 150 devices failed: %s", code)
	}
}

func TestChartMarkersExcludeHealthSpikesAndKeepEvents(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	for i := range 40 {
		at := equipment.PPTime(now.Add(time.Duration(i-45) * time.Second))
		aceiteC2Exec(t, j, `INSERT INTO device_events(device_id,kind,at,subject,source)
			VALUES(?,'HEALTH_SPIKE',?,'CPU','collector')`, target.Device.ID, at)
	}
	rebootAt := equipment.PPTime(now.Add(-time.Second))
	aceiteC2Exec(t, j, `INSERT INTO device_events(device_id,kind,at,subject,source)
		VALUES(?,'REBOOT',?,'fixture','collector')`, target.Device.ID, rebootAt)
	markers := (monitoringQuery{j.st.unit}).queryEventMarkers(ctx, target.Device.ID, now.Add(-time.Hour).Unix(), now.Unix())
	if len(markers) != 1 || markers[0].Kind != "REBOOT" {
		t.Fatalf("expected only the reboot marker; got %d markers", len(markers))
	}
	_, count, _, code := j.st.ListEventPage(ctx, companyX, equipment.EventQuery{
		DeviceID: target.Device.ID, Kind: "HEALTH_SPIKE",
	})
	if code != equipment.OK || count != 40 {
		t.Fatalf("expected all 40 spike events, got %d (%s)", count, code)
	}
}
