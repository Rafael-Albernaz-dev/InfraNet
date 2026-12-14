package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"log"
	"net"
	"net/netip"
	"strings"
	"time"
)

const (
	deviceLogGroupWindow = time.Hour
	deviceLogRetention   = 90 * 24 * time.Hour
)

type deviceLogMark struct {
	has  bool
	at   time.Time
	raw  string
	line uint64
}

func readDeviceLogMark(ctx context.Context, tx *sql.Tx, deviceID string) (deviceLogMark, error) {
	var raw string
	var lineID int64
	err := tx.QueryRowContext(ctx, "SELECT at,line_id FROM device_log_mark WHERE device_id=?", deviceID).Scan(&raw, &lineID)
	if err == sql.ErrNoRows {
		return deviceLogMark{}, nil
	}
	if err != nil {
		return deviceLogMark{}, err
	}
	parsed, parseErr := time.Parse(time.RFC3339Nano, raw)
	if parseErr != nil {
		return deviceLogMark{}, nil
	}
	var uid uint64
	if lineID > 0 {
		uid = uint64(lineID)
	}
	return deviceLogMark{has: true, at: parsed.UTC(), raw: raw, line: uid}, nil
}

func (m deviceLogMark) isAbove(line equipment.LogLine) bool {
	if !m.has {
		return true
	}
	at := line.At.UTC()
	if at.After(m.at) {
		return true
	}
	return at.Equal(m.at) && line.ID > m.line
}

func storeDeviceLogLinesWithMark(
	ctx context.Context, tx *sql.Tx, deviceID string, mark deviceLogMark, ordered []equipment.LogLine,
) error {
	if len(ordered) == 0 {
		return nil
	}
	stored, grouped, events := 0, 0, 0
	var lastStamp string
	var lastID uint64
	advanced := false
	for _, line := range ordered {
		if !mark.isAbove(line) {
			continue
		}
		class := devicelog.Classify(line.Topics, line.Message)
		wasGrouped, err := upsertDeviceLogLine(ctx, tx, deviceID, line, class)
		if err != nil {
			return err
		}
		if wasGrouped {
			grouped++
		} else {
			stored++
		}
		created, err := upsertDeviceLogEvent(ctx, tx, deviceID, line, class)
		if err != nil {
			return err
		}
		if created {
			events++
		}
		lastStamp, lastID, advanced = equipment.PPTime(line.At), line.ID, true
	}
	if advanced {
		// ignored: Only the SQL error is needed; no result value is consumed.
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO device_log_mark(device_id,at,line_id) VALUES(?,?,?) "+
				"ON CONFLICT(device_id) DO UPDATE SET at=excluded.at,line_id=excluded.line_id",
			deviceID, lastStamp, int64(lastID)); err != nil {
			return err
		}
	}
	log.Printf("device log device=%s stored=%d grouped=%d events=%d", deviceID, stored, grouped, events)
	return nil
}

func upsertDeviceLogLine(
	ctx context.Context, tx *sql.Tx, deviceID string, line equipment.LogLine, class devicelog.Class,
) (bool, error) {
	stamp := equipment.PPTime(line.At)
	cutoff := equipment.PPTime(line.At.Add(-deviceLogGroupWindow))
	var existingAt, existingLast string
	err := tx.QueryRowContext(ctx,
		"SELECT at,last_at FROM device_log_lines WHERE device_id=? AND message=? AND last_at>=? "+
			"ORDER BY last_at DESC LIMIT 1",
		deviceID, line.Message, cutoff).Scan(&existingAt, &existingLast)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	if err == nil {
		nextLast := maxStamp(existingLast, stamp)
		// ignored: Only the SQL error is needed; no result value is consumed.
		_, err = tx.ExecContext(ctx,
			"UPDATE device_log_lines SET repeat=repeat+1,last_at=? WHERE device_id=? AND message=? AND at=?",
			nextLast, deviceID, line.Message, existingAt)
		return true, err
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO device_log_lines(device_id,at,last_at,topics,category,severity,event,message,repeat) "+
			"VALUES(?,?,?,?,?,?,?,?,1)",
		deviceID, stamp, stamp, line.Topics, class.Category, class.Severity, class.Event, line.Message)
	return false, err
}

func upsertDeviceLogEvent(
	ctx context.Context, tx *sql.Tx, deviceID string, line equipment.LogLine, class devicelog.Class,
) (bool, error) {
	if class.Event == "" || class.Event == devicelog.EventPPPSession || class.Event == devicelog.EventPort {
		return false, nil
	}
	stamp := equipment.PPTime(line.At)
	cutoff := equipment.PPTime(line.At.Add(-deviceLogGroupWindow))
	var existingAt, existingLast, existingAfter string
	err := tx.QueryRowContext(ctx,
		"SELECT at,last_at,after_value FROM device_events WHERE device_id=? AND kind=? AND subject=? "+
			"AND COALESCE(NULLIF(last_at,''),at)>=? ORDER BY COALESCE(NULLIF(last_at,''),at) DESC LIMIT 1",
		deviceID, class.Event, class.Subject, cutoff).Scan(&existingAt, &existingLast, &existingAfter)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	if err == nil {
		return false, updateGroupedDeviceEvent(ctx, tx, groupedEventUpdate{
			deviceID: deviceID, class: class, existingAt: existingAt,
			existingLast: existingLast, existingAfter: existingAfter,
			stamp: stamp, message: line.Message,
		})
	}
	beforeVal, afterVal := devicelog.EventDetail(class.Event, line.Message)
	switch class.Event {
	case devicelog.EventConfigChange:
		beforeVal, afterVal = "", devicelog.AccumulateConfigCounts("", devicelog.ConfigAction(line.Message))
	case devicelog.EventRADIUSFallback:
		beforeVal, afterVal = "", devicelog.AccumulateRADIUSFallbackCounts("", devicelog.RADIUSFallbackAction(line.Message))
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,last_at,count,before_value,after_value,source) "+
			"VALUES(?,?,?,?,?,1,?,?,?)",
		deviceID, class.Event, class.Subject, stamp, stamp, beforeVal, afterVal, equipment.EventSourceRouterLog)
	return err == nil, err
}

type groupedEventUpdate struct {
	deviceID      string
	class         devicelog.Class
	existingAt    string
	existingLast  string
	existingAfter string
	stamp         string
	message       string
}

func updateGroupedDeviceEvent(ctx context.Context, tx *sql.Tx, u groupedEventUpdate) error {
	baseLast := u.existingLast
	if baseLast == "" {
		baseLast = u.existingAt
	}
	nextLast := maxStamp(baseLast, u.stamp)
	if u.class.Event == devicelog.EventConfigChange || u.class.Event == devicelog.EventRADIUSFallback {
		var nextAfter string
		if u.class.Event == devicelog.EventConfigChange {
			nextAfter = devicelog.AccumulateConfigCounts(u.existingAfter, devicelog.ConfigAction(u.message))
		} else {
			nextAfter = devicelog.AccumulateRADIUSFallbackCounts(u.existingAfter, devicelog.RADIUSFallbackAction(u.message))
		}
		// ignored: Only the SQL error is needed; no result value is consumed.
		_, err := tx.ExecContext(ctx,
			"UPDATE device_events SET count=count+1,last_at=?,after_value=? "+
				"WHERE device_id=? AND kind=? AND subject=? AND at=?",
			nextLast, nextAfter, u.deviceID, u.class.Event, u.class.Subject, u.existingAt)
		return err
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err := tx.ExecContext(ctx,
		"UPDATE device_events SET count=count+1,last_at=? WHERE device_id=? AND kind=? AND subject=? AND at=?",
		nextLast, u.deviceID, u.class.Event, u.class.Subject, u.existingAt)
	return err
}

func maxStamp(a, b string) string {
	if b > a {
		return b
	}
	return a
}

func (s *Store) ListDeviceLog(
	ctx context.Context, company string, q equipment.LogQuery,
) ([]equipment.LogRow, int, equipment.Code) {
	path, code := s.resolveCompanyReadPath(ctx, company)
	if code != equipment.OK {
		return nil, 0, code
	}
	db, err := openReadOnlyCompanyDB(path)
	if err != nil {
		return nil, 0, equipment.Unavailable
	}
	defer db.Close()
	// WAL keeps the count and page consistent without holding the company lock.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, equipment.Unavailable
	}
	defer tx.Rollback()
	return queryDeviceLogPage(ctx, tx, q)
}

func queryDeviceLogPage(ctx context.Context, tx *sql.Tx, q equipment.LogQuery) ([]equipment.LogRow, int, equipment.Code) {
	where, args := buildDeviceLogWhere(q)
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM device_log_lines l WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, equipment.Unavailable
	}
	limit := q.Limit
	if limit <= 0 || limit > equipment.LogMaxLimit {
		limit = equipment.LogMaxLimit
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := tx.QueryContext(ctx,
		"SELECT l.device_id,COALESCE(NULLIF(d.identity,''),NULLIF(d.name,''),d.address,''),"+
			"l.at,l.last_at,l.topics,l.category,l.severity,l.message,l.event,l.repeat,COALESCE(c.username,'') "+
			"FROM device_log_lines l LEFT JOIN devices d ON d.id=l.device_id "+
			"LEFT JOIN credentials c ON c.id=d.credential_id WHERE "+where+
			" ORDER BY l.last_at DESC,l.at DESC,l.message ASC LIMIT ? OFFSET ?",
		queryArgs...)
	if err != nil {
		return nil, 0, equipment.Unavailable
	}
	defer rows.Close()
	ownIPs := localInterfaceIPs()
	out := []equipment.LogRow{}
	for rows.Next() {
		var row equipment.LogRow
		var credUser string
		if err = rows.Scan(&row.DeviceID, &row.Device, &row.At, &row.LastAt, &row.Topics, &row.Category, &row.Severity,
			&row.Message, &row.Event, &row.Repeat, &credUser); err != nil {
			return nil, 0, equipment.Unavailable
		}
		row.Own = devicelog.IsOwnDeviceAccess(row.Message, credUser, ownIPs)
		out = append(out, row)
	}
	if rows.Err() != nil {
		return nil, 0, equipment.Unavailable
	}
	return out, total, equipment.OK
}

func buildDeviceLogWhere(q equipment.LogQuery) (string, []any) {
	clauses := []string{"1=1"}
	args := []any{}
	if id := strings.TrimSpace(q.DeviceID); id != "" {
		clauses = append(clauses, "l.device_id=?")
		args = append(args, id)
	}
	if q.Category != "" {
		clauses = append(clauses, "l.category=?")
		args = append(args, q.Category)
	}
	if q.Problems {
		clauses = append(clauses, "l.severity IN ('warning','error')")
	}
	if login := strings.TrimSpace(q.Login); login != "" {
		lower := strings.ToLower(login)
		clauses = append(clauses, `(LOWER(l.message) LIKE ? ESCAPE '\' OR (' ' || LOWER(l.message) || ' ') GLOB ?)`)
		args = append(args,
			"%<pppoe-"+escapeLike(lower)+">%",
			"*[^a-z0-9_.-]"+escapeGlob(lower)+"[^a-z0-9_.-]*",
		)
	}
	if q.From != "" {
		clauses = append(clauses, "l.last_at>=?")
		args = append(args, q.From)
	}
	if q.To != "" {
		clauses = append(clauses, "l.at<=?")
		args = append(args, q.To)
	}
	return strings.Join(clauses, " AND "), args
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func escapeGlob(s string) string {
	r := strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]")
	return r.Replace(s)
}

func localInterfaceIPs() map[string]bool {
	ips := map[string]bool{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ips
	}
	for _, a := range addrs {
		var raw net.IP
		switch v := a.(type) {
		case *net.IPNet:
			raw = v.IP
		case *net.IPAddr:
			raw = v.IP
		}
		if addr, ok := netip.AddrFromSlice(raw); ok {
			ips[addr.Unmap().String()] = true
		}
	}
	return ips
}
