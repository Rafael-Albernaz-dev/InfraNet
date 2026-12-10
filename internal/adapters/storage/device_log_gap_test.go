package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestLegacyEmptyLogGapStaysInDatabaseButIsHiddenFromListsAndTotals(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)

	// Simulate a legacy LOG_GAP row already persisted with empty before_value and after_value.
	if _, err := j.st.unit.ExecContext(ctx,
		"INSERT INTO device_events(device_id,kind,subject,at,before_value,after_value,source) VALUES(?,'LOG_GAP','',?,'','',?)",
		target.Device.ID, equipment.PPTime(t0), equipment.EventSourceRouterLog); err != nil {
		t.Fatal(err)
	}

	rows, total, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{})
	if code != equipment.OK || total != 0 || len(rows) != 0 {
		t.Fatalf("legacy empty LOG_GAP leaked into general list: code=%s total=%d rows=%+v", code, total, rows)
	}
	byKind, kindTotal, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{
		DeviceID: target.Device.ID, Kind: "LOG_GAP",
	})
	if code != equipment.OK || kindTotal != 0 || len(byKind) != 0 {
		t.Fatalf("legacy empty LOG_GAP leaked into filtered list: code=%s total=%d rows=%+v", code, kindTotal, byKind)
	}
	if rawCount := aceiteEvCount(t, j, "SELECT COUNT(*) FROM device_events WHERE kind='LOG_GAP'"); rawCount != 1 {
		t.Fatalf("legacy row must remain untouched in database: got %d", rawCount)
	}
}
