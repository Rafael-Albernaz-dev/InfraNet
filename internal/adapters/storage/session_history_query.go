package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"strings"
	"time"
	"unicode/utf8"
)

func (s *Store) clockNow() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Store) PPSessionHistory(ctx context.Context, company string, in equipment.PPInput) (equipment.PPView, equipment.Code) {
	v := equipment.PPView{History: []equipment.PPSessionHistory{}}
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return v, equipment.Changed
	}
	if s.checkActive() != nil {
		return v, equipment.Unavailable
	}
	if !validHistoryQuery(in) {
		return v, equipment.Invalid
	}
	tx, err := s.unit.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return v, equipment.Unavailable
	}
	defer tx.Rollback()
	return querySessionHistory(ctx, tx, in, s.clockNow(), v)
}

func querySessionHistory(
	ctx context.Context, tx *sql.Tx, in equipment.PPInput, now time.Time, v equipment.PPView,
) (equipment.PPView, equipment.Code) {
	generationQuery := "SELECT generation FROM session_history_generation WHERE singleton=1"
	if err := tx.QueryRowContext(ctx, generationQuery).Scan(&v.HistoryGeneration); err != nil {
		return v, equipment.Unavailable
	}
	if in.HistoryGeneration != "" && in.HistoryGeneration != v.HistoryGeneration {
		return v, equipment.CursorInvalid
	}
	cut := historyCutoff(now, in.HistoryPeriod, in.HistoryDays)
	where, order, args := historyQuerySQL(in, cut)
	if err := tx.QueryRowContext(ctx, "SELECT count(*)"+where, args...).Scan(&v.Total); err != nil {
		return v, equipment.Unavailable
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT id,kind,device_id,login,connected_at,disconnected_at,reason,row_json"+where+order+" LIMIT ? OFFSET ?",
		append(args, equipment.PageSize, in.Offset)...)
	if err != nil {
		return v, equipment.Unavailable
	}
	items, code := scanHistoryRows(rows)
	if code != equipment.OK {
		return v, code
	}
	if code = fillHistoryOutages(ctx, tx, items); code != equipment.OK {
		return v, code
	}
	if in.Login != "" {
		v.Availability, err = historyAvailability(ctx, tx, in.Login, now)
		if err != nil {
			return v, equipment.Unavailable
		}
	}
	v.History = items
	v.NextOffset = in.Offset + len(v.History)
	v.More = v.NextOffset < v.Total
	return v, equipment.OK
}

func scanHistoryRows(rows *sql.Rows) ([]equipment.PPSessionHistory, equipment.Code) {
	defer rows.Close()
	items := []equipment.PPSessionHistory{}
	for rows.Next() {
		var row equipment.PPSessionHistory
		var raw string
		if rows.Scan(&row.ID, &row.Kind, &row.DeviceID, &row.Login,
			&row.Connected, &row.Disconnected, &row.Reason, &raw) != nil ||
			json.Unmarshal([]byte(raw), &row.Row) != nil {
			return nil, equipment.Unavailable
		}
		items = append(items, row)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return items, equipment.OK
}

func historyQuerySQL(in equipment.PPInput, cut string) (string, string, []any) {
	if in.Login != "" {
		clauses := []string{"login IN (?, '')", "(login<>'' OR kind='gap')", "(disconnected_at='' OR disconnected_at>=?)"}
		args := []any{in.Login, cut}
		if in.DeviceID != "" {
			clauses = append(clauses, "device_id=?")
			args = append(args, in.DeviceID)
		} else {
			clauses = append(clauses, "device_id IN (SELECT id FROM devices)")
		}
		if in.HistoryReason != "" {
			clauses = append(clauses, "reason=?")
			args = append(args, in.HistoryReason)
		}
		return " FROM session_history WHERE " + strings.Join(clauses, " AND "),
			" ORDER BY COALESCE(NULLIF(connected_at,''),disconnected_at) DESC,id DESC", args
	}
	clauses := []string{"disconnected_at<>''"}
	args := []any{}
	if in.DeviceID != "" {
		clauses = append(clauses, "device_id=?")
		args = append(args, in.DeviceID)
	}
	if cut != "" {
		clauses = append(clauses, "disconnected_at>=?")
		args = append(args, cut)
	}
	if in.HistoryReason != "" {
		clauses = append(clauses, "reason=?")
		args = append(args, in.HistoryReason)
	}
	return " FROM session_history WHERE " + strings.Join(clauses, " AND "),
		" ORDER BY disconnected_at DESC,id DESC", args
}

func historyCutoff(now time.Time, period string, days int) string {
	switch period {
	case "today":
		y, m, d := now.Date()
		return equipment.PPTime(time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UTC())
	case "24h":
		return equipment.PPTime(now.Add(-24 * time.Hour).UTC())
	case "7d":
		return equipment.PPTime(now.Add(-7 * 24 * time.Hour).UTC())
	case "30d":
		return equipment.PPTime(now.Add(-30 * 24 * time.Hour).UTC())
	case "90d":
		return equipment.PPTime(now.Add(-90 * 24 * time.Hour).UTC())
	}
	if days > 0 {
		return equipment.PPTime(now.Add(-time.Duration(days) * 24 * time.Hour).UTC())
	}
	return ""
}

func fillHistoryOutages(ctx context.Context, db queryer, items []equipment.PPSessionHistory) equipment.Code {
	for i := range items {
		if items[i].Kind != "session" || items[i].Disconnected == "" {
			continue
		}
		outage, stillOut, err := sessionOutage(ctx, db, items[i])
		if err != nil {
			return equipment.Unavailable
		}
		items[i].OutageSeconds = outage
		items[i].StillOut = stillOut
	}
	return equipment.OK
}

func sessionOutage(ctx context.Context, db queryer, item equipment.PPSessionHistory) (*int64, bool, error) {
	disc, err := time.Parse(time.RFC3339Nano, item.Disconnected)
	if err != nil {
		return nil, false, nil
	}
	prefix := item.Disconnected
	if len(prefix) > 19 {
		prefix = prefix[:19]
	}
	rows, err := db.QueryContext(ctx,
		"SELECT connected_at FROM session_history WHERE device_id=? AND login=? AND kind='session' "+
			"AND connected_at>=? AND id<>? ORDER BY connected_at ASC LIMIT 8",
		item.DeviceID, item.Login, prefix, item.ID)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var best time.Time
	found := false
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, false, err
		}
		cand, parseErr := time.Parse(time.RFC3339Nano, raw)
		if parseErr != nil || cand.Before(disc) {
			continue
		}
		if !found || cand.Before(best) {
			best = cand
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if !found {
		return nil, true, nil
	}
	secs := int64(best.Sub(disc) / time.Second)
	return &secs, false, nil
}

func validHistoryQuery(in equipment.PPInput) bool {
	if (in.DeviceID != "" && !access.ValidCompanyID(in.DeviceID)) ||
		len(in.Login) > 256 ||
		!utf8.ValidString(in.Login) ||
		len(in.HistoryReason) > 256 ||
		!utf8.ValidString(in.HistoryReason) ||
		in.Offset < 0 ||
		!validHistoryPeriod(in.HistoryPeriod) {
		return false
	}
	return in.HistoryDays == 0 || in.HistoryDays == 1 ||
		in.HistoryDays == 7 || in.HistoryDays == 30 || in.HistoryDays == 90
}

func validHistoryPeriod(period string) bool {
	switch period {
	case "", "today", "24h", "7d", "30d", "90d":
		return true
	default:
		return false
	}
}
