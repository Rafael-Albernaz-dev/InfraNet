package storage

import (
	"context"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func TestGatewayEventRecordsOneIntervalWithoutDeviceOutage(t *testing.T) {
	j, target := ppStoreSetup(t)
	at := time.Now().UTC().Add(-time.Hour)
	start, recovered := at.Add(time.Minute), at.Add(3*time.Minute)
	snap := aceiteEvOnly(target, pulse.NetworkOK, pulse.Online, at)
	aceiteEvSave(t, j, snap, at)
	snap.GatewayDownSince = start
	aceiteEvSave(t, j, snap, start)
	aceiteEvSave(t, j, snap, start.Add(time.Minute))
	snap.GatewayDownSince = time.Time{}
	aceiteEvSave(t, j, snap, recovered)
	assertGatewayInterval(t, j, start, recovered)
	if got := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind IN ('NO_NETWORK','OFFLINE')"); got != 0 {
		t.Fatalf("gateway loss recorded %d outages", got)
	}
}

func assertGatewayInterval(t *testing.T, j *journey, start, end time.Time) {
	t.Helper()
	const query = "SELECT count(*), min(started_at), max(ended_at) FROM events WHERE kind=?"
	var count int
	var since, recovered string
	err := j.st.unit.QueryRowContext(context.Background(), query, pulse.EventGatewayNoResponse).Scan(&count, &since, &recovered)
	if err != nil || count != 1 || since != equipment.PPTime(start) || recovered != equipment.PPTime(end) {
		t.Fatalf("gateway interval count=%d start=%q end=%q error=%v", count, since, recovered, err)
	}
}

func TestConnectivityMigrationPreservesHistoricalEventsAndIsAtomic(t *testing.T) {
	j := newJourneyWithCompany(t)
	db := j.st.unit
	_, oldView, found := strings.Cut(companyWorkspaceDeviceSchema, "CREATE VIEW")
	if !found {
		t.Fatal("previous events view missing")
	}
	aceiteC2Exec(t, j, "DROP VIEW events")
	dropEventRecordsFixtureSchema(t, j)
	rewind := "DROP TABLE collector_connectivity_events; DELETE FROM schema_migrations WHERE version>=32;"
	if _, err := db.Exec(rewind + " CREATE VIEW" + oldView); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO network_events(kind,started_at,ended_at) VALUES('NO_EDGE_ACCESS','a','b')"); err != nil {
		t.Fatal(err)
	}
	if err := applyCompanyMigration(db, 32, companyConnectivityEventsSchema+"\nSELECT * FROM invalid_migration_table;"); err == nil {
		t.Fatal("broken migration committed")
	}
	if got := aceiteEvCount(t, j, "SELECT MAX(version) FROM schema_migrations"); got != 31 {
		t.Fatalf("after failed migration version=%d, want 31", got)
	}
	if err := applyCompanyMigration(db, 32, companyConnectivityEventsSchema); err != nil {
		t.Fatal(err)
	}
	if got := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='NO_EDGE_ACCESS' AND started_at='a' AND ended_at='b'"); got != 1 {
		t.Fatalf("historical edge event count=%d, want 1", got)
	}
}
