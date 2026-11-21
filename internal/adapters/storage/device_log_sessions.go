package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"time"
)

type unseenLogDrop struct {
	login  string
	stamp  string
	at     time.Time
	reason string
}

func saveUnseenLogSessions(ctx context.Context, tx *sql.Tx, deviceID string, now time.Time, batch []equipment.LogLine) error {
	drops, err := pendingLogDrops(ctx, tx, deviceID, now.Add(-logReasonMatchWindow-time.Minute))
	if err != nil {
		return err
	}
	changed := false
	for _, drop := range drops {
		created, err := insertUnseenLogSession(ctx, tx, deviceID, drop, batch)
		if err != nil {
			return err
		}
		changed = changed || created
	}
	if changed {
		return bumpSessionHistory(ctx, tx)
	}
	return nil
}

func pendingLogDrops(ctx context.Context, tx *sql.Tx, deviceID string, cutoff time.Time) ([]unseenLogDrop, error) {
	// RFC3339Nano omits zero fractions. Round the SQL upper bound up and compare exact instants below.
	rows, err := tx.QueryContext(ctx, `SELECT login,at,reason FROM ppp_log_reasons
 WHERE device_id=? AND session_id=0 AND at<? ORDER BY at,login`,
		deviceID, equipment.PPTime(cutoff.Truncate(time.Second).Add(time.Second)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var drops []unseenLogDrop
	for rows.Next() {
		var drop unseenLogDrop
		if err = rows.Scan(&drop.login, &drop.stamp, &drop.reason); err != nil {
			return nil, err
		}
		at, parseErr := time.Parse(time.RFC3339Nano, drop.stamp)
		if parseErr == nil && at.Before(cutoff) {
			drop.at = at
			drops = append(drops, drop)
		}
	}
	return drops, rows.Err()
}

func insertUnseenLogSession(
	ctx context.Context, tx *sql.Tx, deviceID string, drop unseenLogDrop, batch []equipment.LogLine,
) (bool, error) {
	covered, err := sessionCoversLogDrop(ctx, tx, deviceID, drop)
	if err != nil || covered {
		return false, err
	}
	start, err := findLogSessionStart(ctx, tx, deviceID, drop, batch)
	if err != nil {
		return false, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `INSERT INTO session_history
 (device_id,login,session_key,kind,connected_at,disconnected_at,reason,row_json)
 VALUES(?,?,'','session',?,?,?,'{}') RETURNING id`, deviceID, drop.login, start, drop.stamp, drop.reason).Scan(&id)
	if err != nil {
		return false, err
	}
	return true, markLogReasonUsed(ctx, tx, deviceID, drop.login, drop.stamp, id)
}

func sessionCoversLogDrop(ctx context.Context, tx *sql.Tx, deviceID string, drop unseenLogDrop) (bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT connected_at,disconnected_at FROM session_history
 WHERE device_id=? AND login=? AND kind='session'
 AND (disconnected_at=? OR (julianday(connected_at)<=julianday(?)
 AND (disconnected_at='' OR julianday(disconnected_at)>=julianday(?))))`,
		deviceID, drop.login, drop.stamp, drop.stamp, drop.stamp)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	// The SQL date filter narrows the candidates. Keep full timestamp precision when deciding coverage.
	for rows.Next() {
		var start, end string
		if err = rows.Scan(&start, &end); err != nil {
			return false, err
		}
		if end == drop.stamp || (start != "" && !logPredatesSession(drop.at, start) && !logFollowsSessionEnd(drop.at, end)) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func logFollowsSessionEnd(logAt time.Time, disconnected string) bool {
	if disconnected == "" {
		return false
	}
	end, err := time.Parse(time.RFC3339Nano, disconnected)
	return err != nil || logAt.After(end)
}

func findLogSessionStart(
	ctx context.Context, tx *sql.Tx, deviceID string, drop unseenLogDrop, batch []equipment.LogLine,
) (string, error) {
	var lastDrop, storedStart string
	authenticated, connected := devicelog.PPPLoginMessages(drop.login)
	err := tx.QueryRowContext(ctx, `WITH prior_ends(at) AS (
 SELECT at FROM ppp_log_reasons WHERE device_id=? AND login=?
 UNION ALL SELECT disconnected_at FROM session_history WHERE device_id=? AND login=? AND kind='session'
	), prior_end(at) AS (SELECT at FROM prior_ends WHERE julianday(at)<julianday(?) ORDER BY julianday(at) DESC LIMIT 1),
	log_starts(at) AS (
	 SELECT last_at FROM device_log_lines WHERE device_id=? AND message IN (?,?)
	 UNION ALL SELECT at FROM device_log_lines WHERE device_id=? AND message IN (?,?) AND repeat<=2
	)
	SELECT COALESCE((SELECT at FROM prior_end),''), COALESCE((
	 SELECT at FROM log_starts WHERE julianday(at)<=julianday(?)
	 AND julianday(at)>COALESCE((SELECT julianday(at) FROM prior_end),0)
	 ORDER BY julianday(at) DESC LIMIT 1
	),'')`, deviceID, drop.login, deviceID, drop.login, drop.stamp,
		deviceID, authenticated, connected, deviceID, authenticated, connected, drop.stamp).Scan(&lastDrop, &storedStart)
	if err != nil {
		return "", err
	}
	return latestLogStart(batch, drop, lastDrop, storedStart)
}

func latestLogStart(batch []equipment.LogLine, drop unseenLogDrop, lastDrop, storedStart string) (string, error) {
	qualified, err := parseStoredLogStartBound(lastDrop, storedStart)
	if err != nil {
		return "", err
	}
	authenticated, connected := devicelog.PPPLoginMessages(drop.login)
	for i := len(batch) - 1; i >= 0; i-- {
		line := batch[i]
		if !line.At.After(qualified) {
			break
		}
		if !line.At.After(drop.at) && (line.Message == authenticated || line.Message == connected) {
			return equipment.PPTime(line.At), nil
		}
	}
	return storedStart, nil
}

func parseStoredLogStartBound(priorDrop, storedStart string) (time.Time, error) {
	stamp := priorDrop
	if storedStart != "" {
		stamp = storedStart
	}
	if stamp == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, stamp)
}
