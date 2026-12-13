package storage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/monitoring"
)

func TestInspectDBStatsCountsMillionRowsWithoutPublishingValues(t *testing.T) {
	j, target := ppStoreSetup(t)
	now := time.Now().UTC()
	ctx := context.Background()
	day := 24 * time.Hour
	privacy := "fixture-login 192.0.2.123 AA:BB:CC:DD:EE:12 fixture-name"
	if _, err := j.st.unit.Exec(`INSERT INTO device_events(device_id,kind,subject,at,before_value,source)
		VALUES (?,'LOGIN_FAILURE',?,?,?,'router_log'),(?,'LOGIN_FAILURE',?,?,?,'router_log'),
		(?,?,?,?,?,'router_log')`, target.Device.ID, privacy, now.Add(-day).Format(time.RFC3339), privacy,
		target.Device.ID, privacy, now.Add(-8*day).Format(time.RFC3339), privacy,
		target.Device.ID, "UNKNOWN_FIXTURE_KIND", privacy, now.Add(-day).Format(time.RFC3339), privacy); err != nil {
		t.Fatal(err)
	}
	if _, err := j.st.unit.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<1000000)
		INSERT INTO monitoring_device_buckets(device_id,resolution,bucket,cpu_n) SELECT ?,60,i,1 FROM n`, target.Device.ID); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	stats, code := j.st.InspectDBStats(ctx, companyX)
	spent := time.Since(start)
	t.Logf("1 million monitoring rows and full migrated schema: %s", spent)
	if code != foundation.OK || spent >= DBStatsBudget {
		t.Fatalf("stats code=%s in %s", code, spent)
	}
	size := stats.Tables["monitoring_device_buckets"]
	if size.Rows != 1000000 || size.Bytes <= 1000000 || stats.DatabaseBytes <= 0 || stats.WALBytes <= 0 {
		t.Fatalf("invalid physical metrics: %+v, db=%d wal=%d", size, stats.DatabaseBytes, stats.WALBytes)
	}
	if stats.Series[monitoring.KindCPU] != 1000000 || stats.Series[monitoring.KindMem] != 0 {
		t.Fatal("series buckets must be counted by populated metric")
	}
	if stats.Events["LOGIN_FAILURE"] != (EventSize{Total: 2, Last7Days: 1}) || stats.Events["OTHER"] != (EventSize{Total: 1, Last7Days: 1}) {
		t.Fatalf("invalid event counts: %v", stats.Events)
	}
	requirePrivateDBStats(t, stats, privacy+" UNKNOWN_FIXTURE_KIND "+target.Device.ID+" "+companyX)
}

func requirePrivateDBStats(t *testing.T, stats *DBStats, values string) {
	t.Helper()
	body, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range strings.Fields(values) {
		if strings.Contains(string(body), private) {
			t.Fatal("aggregates exposed source row values")
		}
	}
}
