package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/modules/pulse"
	"log"
	"sort"
	"strconv"
	"time"
)

const (
	logReasonMatchWindow = 3 * time.Minute
	logReasonRetention   = 48 * time.Hour
	apSampleRetention    = 5 * time.Minute
	apClientLossWindow   = 2 * time.Minute
	apClientLossDebounce = 10 * time.Minute
)

type portLinkChange struct {
	iface string
	up    bool
	speed string
}

// Without uptime the collector stores the sample time as a display fallback.
// It cannot rule out a log reason that predates that sample.
const logMatchSessionStart = `CASE WHEN json_extract(row_json,'$.row_id')<>''
 AND COALESCE(json_extract(row_json,'$.uptime.known'),0)=0 THEN '' ELSE connected_at END`

func (s *Store) SaveDeviceLog(
	ctx context.Context, company string, target equipment.PPTarget, dlog equipment.DeviceLog,
) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		if code := s.verifyMonitoringSaveTarget(ctx, tx, company, target.Device, target.Credential.Metadata.Revision); code != equipment.OK {
			return code
		}
		if err := saveDeviceLogTx(ctx, tx, target.Device.ID, dlog, time.Now().UTC()); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}

func saveDeviceLogTx(ctx context.Context, tx *sql.Tx, deviceID string, dlog equipment.DeviceLog, now time.Time) error {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	ordered := append([]equipment.LogLine(nil), dlog.Lines...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if !ordered[i].At.Equal(ordered[j].At) {
			return ordered[i].At.Before(ordered[j].At)
		}
		return ordered[i].ID < ordered[j].ID
	})
	reasons, ports := 0, 0
	for _, line := range ordered {
		if login, reason, ok := pppoe.LogDisconnect(line.Message); ok {
			reasons++
			if err := saveLogDisconnect(ctx, tx, deviceID, line.At, login, reason); err != nil {
				return err
			}
			continue
		}
		if iface, up, speed, ok := pppoe.LogPortLink(line.Message); ok {
			ports++
			if err := saveLogPortLink(ctx, tx, deviceID, line.At, portLinkChange{iface: iface, up: up, speed: speed}); err != nil {
				return err
			}
		}
	}
	mark, err := readDeviceLogMark(ctx, tx, deviceID)
	if err != nil {
		return err
	}
	if err := recordDeviceLogGap(ctx, tx, deviceID, dlog.Limited, mark, ordered); err != nil {
		return err
	}
	if len(dlog.Lines) > 0 {
		log.Printf("router log device=%s lines=%d reasons=%d ports=%d limited=%t",
			deviceID, len(dlog.Lines), reasons, ports, dlog.Limited)
	}
	if err := storeDeviceLogLinesWithMark(ctx, tx, deviceID, mark, ordered); err != nil {
		return err
	}
	return saveUnseenLogSessions(ctx, tx, deviceID, now, ordered)
}

func recordDeviceLogGap(
	ctx context.Context, tx *sql.Tx, deviceID string, limited bool, mark deviceLogMark, ordered []equipment.LogLine,
) error {
	if !limited || !mark.has || len(ordered) == 0 || !ordered[0].At.After(mark.at) {
		return nil
	}
	gapAt := ordered[len(ordered)-1].At
	beforeVal := equipment.PPTime(mark.at)
	afterVal := equipment.PPTime(ordered[0].At)
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err := tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source) "+
			"VALUES(?,'LOG_GAP','',?,?,?,?)",
		deviceID, equipment.PPTime(gapAt), beforeVal, afterVal, equipment.EventSourceRouterLog)
	return err
}

// A log line closes one session only (column session_id, 0 while unused). A client
// that drops, reconnects and drops again within 3 min must not hand the first line
// to the second session, also when the 300 lines are read again after a restart
// (L-EVENTOS-B audit, correction 1).
func saveLogDisconnect(
	ctx context.Context, tx *sql.Tx, deviceID string, at time.Time, login, reason string,
) error {
	stamp := equipment.PPTime(at)
	// ignored: Only the SQL error is needed; no result value is consumed.
	if _, err := tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO ppp_log_reasons(device_id,login,at,reason) VALUES(?,?,?,?)",
		deviceID, login, stamp, reason); err != nil {
		return err
	}
	var used int64
	if err := tx.QueryRowContext(ctx, "SELECT session_id FROM ppp_log_reasons WHERE device_id=? AND login=? AND at=?",
		deviceID, login, stamp).Scan(&used); err != nil || used != 0 {
		return err
	}
	id, err := applyLogReasonToSession(ctx, tx, deviceID, login, at, reason)
	if err != nil || id == 0 {
		return err
	}
	return markLogReasonUsed(ctx, tx, deviceID, login, stamp, id)
}

func markLogReasonUsed(ctx context.Context, tx *sql.Tx, deviceID, login, stamp string, session int64) error {
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err := tx.ExecContext(ctx, "UPDATE ppp_log_reasons SET session_id=? WHERE device_id=? AND login=? AND at=?",
		session, deviceID, login, stamp)
	return err
}

func applyLogReasonToSession(
	ctx context.Context, tx *sql.Tx, deviceID, login string, logAt time.Time, reason string,
) (int64, error) {
	low := equipment.PPTime(logAt.Add(-logReasonMatchWindow - time.Second))
	high := equipment.PPTime(logAt.Add(logReasonMatchWindow + time.Second))
	rows, err := tx.QueryContext(ctx,
		"SELECT id,disconnected_at,"+logMatchSessionStart+" FROM session_history WHERE device_id=? AND login=? AND kind='session' "+
			"AND disconnected_at<>'' AND disconnected_at>=? AND disconnected_at<=? AND (reason='' OR reason=?) ORDER BY id DESC",
		deviceID, login, low, high, pppoe.UnknownDisconnectReason)
	if err != nil {
		return 0, err
	}
	var bestID int64
	var bestAt time.Time
	var bestDiff time.Duration
	for rows.Next() {
		var id int64
		var raw, start string
		if err = rows.Scan(&id, &raw, &start); err != nil {
			rows.Close()
			return 0, err
		}
		parsed, parseErr := time.Parse(time.RFC3339Nano, raw)
		if parseErr != nil || logPredatesSession(logAt, start) {
			continue
		}
		diff := absDuration(parsed.Sub(logAt))
		if diff > logReasonMatchWindow {
			continue
		}
		if bestID == 0 || diff < bestDiff {
			bestID, bestAt, bestDiff = id, parsed, diff
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil || bestID == 0 {
		return 0, err
	}
	chosen := bestAt
	if logAt.Before(bestAt) {
		chosen = logAt
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"UPDATE session_history SET disconnected_at=?,reason=? WHERE id=?",
		equipment.PPTime(chosen), reason, bestID)
	return bestID, err
}

// sessionLogReason returns the reason and close time of a session the collector
// just saw end, from an unused log line, and marks that line as used.
func sessionLogReason(
	ctx context.Context, tx *sql.Tx, deviceID string, id int64, at time.Time,
) (string, string, error) {
	reason, disconnectedAt := pppoe.UnknownDisconnectReason, equipment.PPTime(at)
	var login, start string
	if err := tx.QueryRowContext(ctx, "SELECT login,"+logMatchSessionStart+" FROM session_history WHERE id=?", id).
		Scan(&login, &start); err != nil || login == "" {
		return reason, disconnectedAt, nil
	}
	found, lineAt, err := findLogDisconnectReason(ctx, tx, deviceID, login, start, at)
	if err != nil || found == "" {
		return reason, disconnectedAt, err
	}
	if lineAt.Before(at) {
		disconnectedAt = equipment.PPTime(lineAt)
	}
	return found, disconnectedAt, markLogReasonUsed(ctx, tx, deviceID, login, equipment.PPTime(lineAt), id)
}

func findLogDisconnectReason(
	ctx context.Context, tx *sql.Tx, deviceID, login, start string, disconnectAt time.Time,
) (string, time.Time, error) {
	low := equipment.PPTime(disconnectAt.Add(-logReasonMatchWindow - time.Second))
	high := equipment.PPTime(disconnectAt.Add(logReasonMatchWindow + time.Second))
	rows, err := tx.QueryContext(ctx,
		"SELECT at,reason FROM ppp_log_reasons WHERE device_id=? AND login=? AND session_id=0 AND at>=? AND at<=? ORDER BY at DESC",
		deviceID, login, low, high)
	if err != nil {
		return "", time.Time{}, err
	}
	defer rows.Close()
	var bestAt time.Time
	var bestReason string
	var bestDiff time.Duration
	for rows.Next() {
		var raw, reason string
		if err = rows.Scan(&raw, &reason); err != nil {
			return "", time.Time{}, err
		}
		parsed, parseErr := time.Parse(time.RFC3339Nano, raw)
		if parseErr != nil || logPredatesSession(parsed, start) {
			continue
		}
		diff := absDuration(disconnectAt.Sub(parsed))
		if diff > logReasonMatchWindow {
			continue
		}
		if bestReason == "" || diff < bestDiff {
			bestAt, bestReason, bestDiff = parsed, reason, diff
		}
	}
	return bestReason, bestAt, rows.Err()
}

func logPredatesSession(logAt time.Time, connected string) bool {
	if connected == "" {
		return false
	}
	start, err := time.Parse(time.RFC3339Nano, connected)
	return err != nil || logAt.Before(start)
}

func saveLogPortLink(ctx context.Context, tx *sql.Tx, deviceID string, at time.Time, link portLinkChange) error {
	stamp := equipment.PPTime(at)
	if !link.up {
		// ignored: Only the SQL error is needed; no result value is consumed.
		_, err := tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source) "+
				"VALUES(?,'PORT_DOWN',?,?,'','',?)",
			deviceID, link.iface, stamp, equipment.EventSourceRouterLog)
		return err
	}
	var prevSpeed string
	err := tx.QueryRowContext(ctx,
		"SELECT after_value FROM device_events WHERE device_id=? AND kind='PORT_UP' AND subject=? AND at<? "+
			"ORDER BY at DESC LIMIT 1",
		deviceID, link.iface, stamp).Scan(&prevSpeed)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil && prevSpeed != "" && link.speed != "" && prevSpeed != link.speed {
		// ignored: Only the SQL error is needed; no result value is consumed.
		if _, err = tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source) "+
				"VALUES(?,'PORT_SPEED',?,?,?,?,?)",
			deviceID, link.iface, stamp, prevSpeed, link.speed, equipment.EventSourceRouterLog); err != nil {
			return err
		}
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source) "+
			"VALUES(?,'PORT_UP',?,?,'',?,?)",
		deviceID, link.iface, stamp, link.speed, equipment.EventSourceRouterLog)
	return err
}

func recordAPClients(ctx context.Context, tx *sql.Tx, deviceID string, reading pulse.Reading) error {
	if reading.At.IsZero() {
		return nil
	}
	previous, err := readRecentAPSamples(ctx, tx, deviceID, reading.At)
	if err != nil {
		return err
	}
	stamp := equipment.PPTime(reading.At)
	// ignored: Only the SQL error is needed; no result value is consumed.
	if _, err = tx.ExecContext(ctx,
		"INSERT OR REPLACE INTO ap_client_samples(device_id,at,clients) VALUES(?,?,?)",
		deviceID, stamp, reading.Clients); err != nil {
		return err
	}
	peak, lost := pulse.ClientsLost(previous, pulse.ClientSample{At: reading.At, Clients: reading.Clients})
	if !lost {
		return nil
	}
	recent, err := hasRecentAPClientsLost(ctx, tx, deviceID, reading.At)
	if err != nil || recent {
		return err
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source) "+
			"VALUES(?,'AP_CLIENTS_LOST','',?,?,?,?)",
		deviceID, stamp, strconv.Itoa(peak), strconv.Itoa(reading.Clients), equipment.EventSourceCollector)
	return err
}

func readRecentAPSamples(ctx context.Context, tx *sql.Tx, deviceID string, at time.Time) ([]pulse.ClientSample, error) {
	low := equipment.PPTime(at.Add(-apClientLossWindow - time.Second))
	rows, err := tx.QueryContext(ctx,
		"SELECT at,clients FROM ap_client_samples WHERE device_id=? AND at>=?",
		deviceID, low)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []pulse.ClientSample{}
	for rows.Next() {
		var raw string
		var clients int
		if err = rows.Scan(&raw, &clients); err != nil {
			return nil, err
		}
		parsed, parseErr := time.Parse(time.RFC3339Nano, raw)
		if parseErr != nil || !parsed.Before(at) {
			continue
		}
		out = append(out, pulse.ClientSample{At: parsed, Clients: clients})
	}
	return out, rows.Err()
}

func hasRecentAPClientsLost(ctx context.Context, tx *sql.Tx, deviceID string, at time.Time) (bool, error) {
	low := equipment.PPTime(at.Add(-apClientLossDebounce - time.Second))
	var raw string
	err := tx.QueryRowContext(ctx,
		"SELECT at FROM device_events WHERE device_id=? AND kind='AP_CLIENTS_LOST' AND at>=? ORDER BY at DESC LIMIT 1",
		deviceID, low).Scan(&raw)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	last, parseErr := time.Parse(time.RFC3339Nano, raw)
	if parseErr != nil {
		return false, nil
	}
	return at.Sub(last) < apClientLossDebounce, nil
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
