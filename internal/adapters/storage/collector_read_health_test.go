package storage

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func TestCollectorSamplingStatusUsesTheRecentTimeRange(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	now := time.Unix(1000, 0)
	if _, err := j.st.unit.ExecContext(ctx, `INSERT INTO collector_samples VALUES
	 ('ping',?,940,1),('ping',?,950,0),('ping',?,980,1),('metric',?,990,1)`,
		"expired", target.Device.ID, target.Device.ID, "metric-only"); err != nil {
		t.Fatal(err)
	}
	if got, age := j.st.companySamplingStatus(ctx, now); got != 1 || age != 20 {
		t.Fatalf("sampling status = %d devices, age %d; want 1 device, age 20", got, age)
	}
	rows, err := j.st.unit.QueryContext(ctx, "EXPLAIN QUERY PLAN "+collectorSamplingStatusSQL, now.Unix()-60)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var recentRange bool
	for rows.Next() {
		var id, parent, auxiliary int
		var detail string
		if err = rows.Scan(&id, &parent, &auxiliary, &detail); err != nil {
			t.Fatal(err)
		}
		recentRange = recentRange || strings.Contains(detail, "collector_samples_retention (at_bucket>?)")
	}
	if rows.Err() != nil || !recentRange {
		t.Fatalf("sampling query must seek to the start of the recent time range: %v", rows.Err())
	}
}

func TestReadFailuresOpenSingleEventAndUpdateCount(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	aceiteEvSave(t, j, aceiteEvOnly(target, pulse.NetworkOK, pulse.Online, base), base)
	credRev := target.Credential.Metadata.Revision

	for i := 0; i < 2; i++ {
		at := base.Add(time.Duration(i+1) * time.Minute)
		att := pulse.ReadAttempt{At: at, Fault: pulse.ReadLost, DurationMS: 4200, CredentialRevision: credRev}
		if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att, pulse.Online, pulse.NetworkOK); code != equipment.OK {
			t.Fatalf("failure %d code=%s", i+1, code)
		}
	}
	if n := readFailingEventCount(t, j, target.Device.ID); n != 0 {
		t.Fatalf("2 failures opened %d events, want 0", n)
	}

	att3 := pulse.ReadAttempt{At: base.Add(3 * time.Minute), Fault: pulse.ReadTimeout, DurationMS: 8800, CredentialRevision: credRev}
	if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att3, pulse.Online, pulse.NetworkOK); code != equipment.OK {
		t.Fatalf("failure 3 code=%s", code)
	}
	assertOpenReadFailingEvent(t, j, target.Device.ID, 3, string(pulse.ReadLost))

	att4 := pulse.ReadAttempt{At: base.Add(4 * time.Minute), Fault: pulse.ReadLost, DurationMS: 5100, CredentialRevision: credRev}
	if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att4, pulse.Online, pulse.NetworkOK); code != equipment.OK {
		t.Fatalf("failure 4 code=%s", code)
	}
	assertOpenReadFailingEvent(t, j, target.Device.ID, 4, string(pulse.ReadLost))
}

func TestNonConsecutiveFailuresIn12hOpenAndSuccessClosesWithDuration(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	aceiteEvSave(t, j, aceiteEvOnly(target, pulse.NetworkOK, pulse.Online, base), base)
	credRev := target.Credential.Metadata.Revision

	for i := 0; i < 10; i++ {
		failAt := base.Add(time.Duration(i*30+1) * time.Minute)
		att := pulse.ReadAttempt{At: failAt, Fault: pulse.ReadTimeout, DurationMS: 6000, CredentialRevision: credRev}
		if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att, pulse.Online, pulse.NetworkOK); code != equipment.OK {
			t.Fatalf("fail %d code=%s", i, code)
		}
		if i < 9 {
			okAt := failAt.Add(time.Minute)
			r := pulse.Reading{Started: okAt.Add(-time.Second), At: okAt, Identity: "AP-NORTE"}
			if code := j.st.SavePulseReading(ctx, companyX, target, r); code != equipment.OK {
				t.Fatalf("ok %d code=%s", i, code)
			}
		}
	}
	assertOpenReadFailingEvent(t, j, target.Device.ID, 10, string(pulse.ReadTimeout))

	recoverAt := base.Add(5*time.Hour + 10*time.Minute)
	r := pulse.Reading{Started: recoverAt.Add(-time.Second), At: recoverAt, Identity: "AP-NORTE"}
	if code := j.st.SavePulseReading(ctx, companyX, target, r); code != equipment.OK {
		t.Fatalf("recovery code=%s", code)
	}
	var started, ended string
	err := j.st.unit.QueryRow(
		"SELECT started_at, ended_at FROM events WHERE device_id=? AND kind=? AND source='collector'",
		target.Device.ID, pulse.EventReadFailing,
	).Scan(&started, &ended)
	if err != nil || started == "" || ended == "" || ended <= started {
		t.Fatalf("closed event started=%q ended=%q err=%v", started, ended, err)
	}
}

func TestOfflineDeviceAndCollectorNoNetworkDoNotCountReadFailures(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	credRev := target.Credential.Metadata.Revision
	aceiteEvSave(t, j, aceiteEvOnly(target, pulse.NetworkOK, pulse.Offline, base), base)

	for i := 0; i < 5; i++ {
		att := pulse.ReadAttempt{
			At: base.Add(time.Duration(i+1) * time.Minute), Fault: pulse.ReadLost, DurationMS: 3000, CredentialRevision: credRev,
		}
		if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att, pulse.Offline, pulse.NetworkOK); code != equipment.OK {
			t.Fatalf("offline failure %d code=%s", i, code)
		}
	}
	if n := readFailingEventCount(t, j, target.Device.ID); n != 0 {
		t.Fatalf("offline device opened %d READ_FAILING events, want 0", n)
	}

	aceiteEvSave(t, j, aceiteEvOnly(target, pulse.NoResponse, pulse.Online, base.Add(10*time.Minute)), base.Add(10*time.Minute))
	for i := 0; i < 5; i++ {
		att := pulse.ReadAttempt{
			At: base.Add(time.Duration(11+i) * time.Minute), Fault: pulse.ReadLost, DurationMS: 3000, CredentialRevision: credRev,
		}
		if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att, pulse.Online, pulse.NoResponse); code != equipment.OK {
			t.Fatalf("no_network failure %d code=%s", i, code)
		}
	}
	if n := readFailingEventCount(t, j, target.Device.ID); n != 0 {
		t.Fatalf("no_network opened %d READ_FAILING events, want 0", n)
	}
}

func TestAuthRefusedMarksNoAccessWithoutRepeatedEvents(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	credRev := target.Credential.Metadata.Revision
	aceiteEvSave(t, j, aceiteEvOnly(target, pulse.NetworkOK, pulse.Online, base), base)

	for i := 0; i < 4; i++ {
		att := pulse.ReadAttempt{
			At: base.Add(time.Duration(i+1) * time.Minute), Fault: pulse.ReadRefused, DurationMS: 400, CredentialRevision: credRev,
		}
		if code := j.st.RecordPulseReadFailure(ctx, companyX, target, att, pulse.Online, pulse.NetworkOK); code != equipment.OK {
			t.Fatalf("auth refused %d code=%s", i, code)
		}
	}
	if n := readFailingEventCount(t, j, target.Device.ID); n != 0 {
		t.Fatalf("auth refused opened %d READ_FAILING events, want 0", n)
	}
	health, code := j.st.ReadCollectorHealth(ctx, companyX, base.Add(5*time.Minute))
	if code != equipment.OK || health.NoAccessCount != 1 || len(health.Devices) == 0 || health.Devices[0].Status != pulse.ReadHealthNoAccess {
		t.Fatalf("want no_access status, got code=%s NoAccessCount=%d devices=%+v", code, health.NoAccessCount, health.Devices)
	}
	if !j.st.IsReadCredentialRefused(ctx, companyX, target.Device.ID, credRev) {
		t.Fatal("expected credential revision to be marked refused")
	}
	if j.st.IsReadCredentialRefused(ctx, companyX, target.Device.ID, credRev+1) {
		t.Fatal("new credential revision must not remain refused")
	}
}

func TestCoverage24hMatchesMeasureCollector(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	seedSyntheticCoverageSamples(t, j, target.Device.ID, end)

	health, code := j.st.ReadCollectorHealth(ctx, companyX, end)
	if code != equipment.OK {
		t.Fatalf("ReadCollectorHealth code=%s", code)
	}
	out := runMeasureCollectorScript(t, j, end)
	pingWant := parseMeasureWindow(t, out, "ping")
	metWant := parseMeasureWindow(t, out, "metric")
	if health.Ping24h != pingWant {
		t.Fatalf("ping mismatch: go=%+v python=%+v\n%s", health.Ping24h, pingWant, out)
	}
	if health.Metric24h != metWant {
		t.Fatalf("metric mismatch: go=%+v python=%+v\n%s", health.Metric24h, metWant, out)
	}
}

func TestReadCollectorHealth2000DevicesP95(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const totalDevices = 2000
	seed2000HealthDevices(t, j, target.Credential.Metadata.ID, end, totalDevices)

	const runs = 20
	durations := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		t0 := time.Now()
		health, code := j.st.ReadCollectorHealth(ctx, companyX, end)
		elapsed := time.Since(t0)
		if code != equipment.OK || len(health.Devices) < totalDevices {
			t.Fatalf("run %d code=%s devices=%d", i, code, len(health.Devices))
		}
		durations = append(durations, elapsed)
	}
	slices.Sort(durations)
	p95 := durations[int(float64(len(durations))*0.95)-1]
	t.Logf("2000 devices ReadCollectorHealth p50=%s p95=%s max=%s", durations[len(durations)/2], p95, durations[len(durations)-1])
	if !raceDetectorEnabled && p95 > 750*time.Millisecond {
		t.Fatalf("p95=%s exceeds 750ms budget", p95)
	}
}

func seedSyntheticCoverageSamples(t *testing.T, j *journey, deviceID string, end time.Time) {
	t.Helper()
	ctx := context.Background()
	start := end.Add(-24 * time.Hour)
	tx, err := j.st.unit.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for ts := start.Unix(); ts < end.Unix(); ts += 10 {
		if ts == start.Unix()+300 {
			continue
		}
		if err := saveCollectorSample(ctx, tx, collectorSample{"ping", deviceID, time.Unix(ts, 0), 10, true}); err != nil {
			t.Fatal(err)
		}
	}
	for ts := start.Unix(); ts < end.Unix(); ts += 60 {
		if ts == start.Unix()+600 || ts == start.Unix()+1200 {
			continue
		}
		ok := ts != start.Unix()+1800
		if err := saveCollectorSample(ctx, tx, collectorSample{"metric", deviceID, time.Unix(ts, 0), 60, ok}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := j.st.unit.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
}

func runMeasureCollectorScript(t *testing.T, j *journey, end time.Time) string {
	t.Helper()
	stateDir := t.TempDir()
	companiesDir := filepath.Join(stateDir, "companies")
	if err := os.MkdirAll(companiesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(j.st.dir, "companies", companyX+".db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(companiesDir, companyX+".db"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join("..", "..", "..", "packaging", "linux", "measure-collector")
	cmd := exec.Command("python3", script, "--state", stateDir, "--end", strconv.FormatInt(end.Unix(), 10), "--seconds", "86400")
	// ignored: measure-collector exits 1 when gaps > 0; output still holds the exact counts.
	out, _ := cmd.CombinedOutput()
	return string(out)
}

func seed2000HealthDevices(t *testing.T, j *journey, credID string, end time.Time, count int) {
	t.Helper()
	ctx := context.Background()
	start := end.Add(-24 * time.Hour)
	tx, err := j.st.unit.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	nowStr := equipment.PPTime(end)
	const insDev = "INSERT INTO devices(id,name,address,role,transport,port,credential_id,fingerprint,trust_origin,revision,active)" +
		" VALUES(?,?,?,'ap','ssh',22,?,'','',1,1)"
	for i := 0; i < count; i++ {
		id, name, addr := fmt.Sprintf("syn-dev-%04d", i), fmt.Sprintf("DEV-%04d", i), fmt.Sprintf("192.0.2.%d", (i%250)+1)
		var credArg any = credID
		if i%20 == 0 {
			credArg = nil
		}
		if _, err := tx.ExecContext(ctx, insDev, id, name, addr, credArg); err != nil {
			t.Fatal(err)
		}
		state := "ONLINE"
		if i%50 == 1 {
			state = "OFFLINE"
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO device_presence(device_id,address,last_online_at,state,since,saved_at) VALUES(?,?,?,?,?,?)",
			id, addr, nowStr, state, nowStr, end.Unix()); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO collector_read_state(device_id,consecutive_failures,last_success_at) VALUES(?,0,?)",
			id, nowStr); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO collector_samples(kind,device_id,at_bucket,success) VALUES('ping',?,?,1),('metric',?,?,1)",
			id, start.Unix(), id, start.Unix()); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO collector_read_attempts(device_id,at_unix,success,fault,duration_ms,credential_rev) VALUES(?,?,1,'',?,1)",
			id, end.Unix()-60, int64(500+(i%4000))); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func readFailingEventCount(t *testing.T, j *journey, deviceID string) int {
	t.Helper()
	return aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE device_id=? AND kind=?", deviceID, pulse.EventReadFailing)
}

func assertOpenReadFailingEvent(t *testing.T, j *journey, deviceID string, wantCount int, wantError string) {
	t.Helper()
	var n, count int
	var ended, after, source string
	const q = "SELECT COUNT(*), COALESCE(MAX(count),0), COALESCE(MAX(ended_at),''), COALESCE(MAX(after_value),''), COALESCE(MAX(source),'')" +
		" FROM events WHERE device_id=? AND kind=?"
	err := j.st.unit.QueryRow(q, deviceID, pulse.EventReadFailing).Scan(&n, &count, &ended, &after, &source)
	if err != nil || n != 1 || count != wantCount || ended != "" || after != wantError || source != "collector" {
		t.Fatalf("open READ_FAILING got n=%d count=%d ended=%q after=%q source=%q err=%v; want n=1 count=%d after=%q",
			n, count, ended, after, source, err, wantCount, wantError)
	}
}

func parseMeasureWindow(t *testing.T, output, kind string) pulse.CoverageWindow {
	t.Helper()
	re := regexp.MustCompile(fmt.Sprintf(`%s esperadas=(\d+) gravadas=(\d+) sucesso=(\d+) lacunas=(\d+)`, kind))
	m := re.FindStringSubmatch(output)
	if len(m) != 5 {
		t.Fatalf("measure-collector output missing %s line:\n%s", kind, output)
	}
	parse := func(s string) int64 {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	return pulse.CoverageWindow{Expected: parse(m[1]), Found: parse(m[2]), Successes: parse(m[3]), Gaps: parse(m[4])}
}
