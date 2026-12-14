package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Drive both lookups from the relevant devices so SQLite seeks on
// (device_id, login) instead of scanning the history table.
const sessionAvailabilitySQL = `
	WITH sources AS MATERIALIZED (
		SELECT d.id, COALESCE(r.removed_at, '') <> '' AS removed
		FROM devices d
		LEFT JOIN ppp_secret_removals r ON r.device_id=d.id AND r.login=:login
		WHERE EXISTS (
			SELECT 1 FROM session_history h WHERE h.device_id=d.id AND h.login=:login AND h.kind='session'
		)
	)
	SELECT h.kind, h.connected_at, h.disconnected_at, s.removed
	FROM sources s CROSS JOIN session_history h
	WHERE h.device_id=s.id AND h.login=:login AND h.kind='session'
	UNION ALL
	SELECT h.kind, h.connected_at, h.disconnected_at, 0
	FROM sources s CROSS JOIN session_history h
	WHERE h.device_id=s.id AND h.login='' AND h.kind='gap'
	  AND (h.disconnected_at='' OR h.disconnected_at>=:cutoff)`

func historyAvailability(
	ctx context.Context, q queryer, login string, now time.Time,
) (*equipment.PPSessionAvailability, error) {
	// Keep the entire cutoff second because stored timestamps can have fractional seconds.
	cutoff := now.Add(-30 * 24 * time.Hour).UTC().Format("2006-01-02T15:04:05")
	rows, err := q.QueryContext(ctx, sessionAvailabilitySQL, sql.Named("login", login), sql.Named("cutoff", cutoff))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var intervals []equipment.PPAvailabilityInterval
	allRemoved := true
	for rows.Next() {
		var kind, connected, disconnected string
		var removed bool
		if err := rows.Scan(&kind, &connected, &disconnected, &removed); err != nil {
			return nil, err
		}
		if kind == "session" && !removed {
			allRemoved = false
		}
		interval, ok := historyAvailabilityInterval(kind, connected, disconnected)
		if ok {
			intervals = append(intervals, interval)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := equipment.CalcPPSessionAvailability(now, intervals, allRemoved)
	return &result, nil
}

func historyAvailabilityInterval(kind, connected, disconnected string) (equipment.PPAvailabilityInterval, bool) {
	start, err := time.Parse(time.RFC3339Nano, connected)
	if err != nil {
		return equipment.PPAvailabilityInterval{}, false
	}
	var end time.Time
	if disconnected != "" {
		end, err = time.Parse(time.RFC3339Nano, disconnected)
		if err != nil {
			return equipment.PPAvailabilityInterval{}, false
		}
	}
	return equipment.PPAvailabilityInterval{Start: start, End: end, Gap: kind == "gap"}, true
}
