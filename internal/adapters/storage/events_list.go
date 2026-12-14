package storage

import (
	"context"
	"database/sql"
	"strings"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) ListEvents(
	ctx context.Context, company string, q equipment.EventQuery,
) ([]equipment.EventRow, int, equipment.Code) {
	// ignored: Older consumers only need the page and total.
	rows, total, _, code := s.ListEventPage(ctx, company, q)
	return rows, total, code
}

func (s *Store) ListEventPage(
	ctx context.Context, company string, q equipment.EventQuery,
) ([]equipment.EventRow, int, equipment.EventCounts, equipment.Code) {
	counts := equipment.EventCounts{}
	path, code := s.resolveCompanyReadPath(ctx, company)
	if code != equipment.OK {
		return nil, 0, counts, code
	}
	db, err := openReadOnlyCompanyDB(path)
	if err != nil {
		return nil, 0, counts, equipment.Unavailable
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, counts, equipment.Unavailable
	}
	defer tx.Rollback()
	rows, total, counts, err := queryEventPage(ctx, tx, q)
	if err != nil {
		return nil, 0, counts, equipment.Unavailable
	}
	return rows, total, counts, equipment.OK
}

func queryEventPage(
	ctx context.Context, tx *sql.Tx, q equipment.EventQuery,
) ([]equipment.EventRow, int, equipment.EventCounts, error) {
	var pending bool
	var counts equipment.EventCounts
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM event_backfill WHERE done=0)").Scan(&pending); err != nil {
		return nil, 0, counts, err
	}
	table := "stored_events"
	if pending {
		table = "events"
	}
	base := buildEventsWhere(q)
	filter := eventPriorityWhere(q)
	total, counts, err := eventPageCounts(ctx, tx, table, base, filter)
	if err != nil {
		return nil, 0, counts, err
	}
	rows, err := queryEventRows(ctx, tx, table, base.sql+filter.sql, append(base.args, filter.args...), q)
	if err == nil && q.EventID != "" && len(rows) == 1 {
		err = fillEventDetails(ctx, tx, table, &rows[0])
	}
	return rows, total, counts, err
}

type eventFilter struct {
	sql  string
	args []any
}

func eventPageCounts(ctx context.Context, tx *sql.Tx, table string, base, filter eventFilter) (
	int, equipment.EventCounts, error,
) {
	var counts equipment.EventCounts
	var matched int
	query := "SELECT COUNT(*) FILTER (WHERE 1=1" + filter.sql + "),COUNT(*) FILTER (WHERE severity='critical')," +
		"COUNT(*) FILTER (WHERE severity='medium'),COUNT(*) FILTER (WHERE severity='low'),COUNT(*) FILTER (WHERE state='open')" +
		" FROM " + table + " e WHERE " + base.sql
	params := append(append([]any{}, filter.args...), base.args...)
	err := tx.QueryRowContext(ctx, query, params...).Scan(&matched, &counts.Critical, &counts.Medium, &counts.Low, &counts.Open)
	return matched, counts, err
}

func queryEventRows(
	ctx context.Context, tx *sql.Tx, table, where string, args []any, q equipment.EventQuery,
) ([]equipment.EventRow, error) {
	limit := q.Limit
	if limit <= 0 || limit > equipment.EventMaxLimit {
		limit = equipment.EventMaxLimit
	}
	query := `SELECT e.device_id,COALESCE(NULLIF(d.identity,''),NULLIF(d.name,''),d.address,''),
		e.kind,e.subject,e.started_at,e.ended_at,e.before_value,e.after_value,e.reason,e.source,e.count,
		e.event_id,e.type,e.severity,e.severity_reason,e.state,e.clients,e.clients_basis,e.subject_kind,e.last_seen_at,
		EXISTS(SELECT 1 FROM device_log_mark m WHERE m.device_id=e.device_id),e.reason_text,e.confidence
		FROM ` + table + ` e LEFT JOIN devices d ON d.id=e.device_id WHERE ` + where +
		" ORDER BY e.sort_at DESC,e.started_at DESC,e.event_id DESC LIMIT ? OFFSET ?"
	rows, err := tx.QueryContext(ctx, query, append(args, limit, max(0, q.Offset))...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []equipment.EventRow{}
	for rows.Next() {
		var row equipment.EventRow
		if err = rows.Scan(&row.DeviceID, &row.Device, &row.Kind, &row.Subject, &row.Started, &row.Ended,
			&row.Before, &row.After, &row.Reason, &row.Source, &row.Count, &row.ID, &row.Type, &row.Severity,
			&row.SeverityReason, &row.State, &row.Clients, &row.ClientsBasis, &row.SubjectKind,
			&row.LastSeen, &row.LogAvailable, &row.ReasonText, &row.Confidence); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func fillEventDetails(ctx context.Context, tx *sql.Tx, table string, row *equipment.EventRow) error {
	var err error
	row.Evidence, err = loadEventEvidence(ctx, tx, row.ID)
	if err != nil {
		return err
	}
	row.Earlier, err = loadEarlierEvents(ctx, tx, table, row)
	if err != nil {
		return err
	}
	return loadGroupedEventDetails(ctx, tx, row)
}

func loadEarlierEvents(ctx context.Context, tx *sql.Tx, table string, row *equipment.EventRow) ([]equipment.EventOccurrence, error) {
	query := `SELECT started_at,ended_at,before_value,after_value FROM ` + table + `
	 WHERE device_id=? AND kind=? AND subject=? AND started_at<?
	  AND started_at>=strftime('%Y-%m-%dT%H:%M:%SZ',?,'-30 days')
	 ORDER BY started_at DESC LIMIT 3`
	rows, err := tx.QueryContext(ctx, query, row.DeviceID, row.Kind, row.Subject, row.Started, row.Started)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []equipment.EventOccurrence
	for rows.Next() {
		var occurrence equipment.EventOccurrence
		if err = rows.Scan(&occurrence.Started, &occurrence.Ended, &occurrence.Before, &occurrence.After); err != nil {
			return nil, err
		}
		out = append(out, occurrence)
	}
	return out, rows.Err()
}

func loadEventEvidence(ctx context.Context, tx *sql.Tx, id string) ([]equipment.EventEvidence, error) {
	rows, err := tx.QueryContext(ctx, "SELECT at,source,summary FROM event_evidence WHERE event_id=? ORDER BY at,source LIMIT 30", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []equipment.EventEvidence
	for rows.Next() {
		var row equipment.EventEvidence
		if err = rows.Scan(&row.At, &row.Source, &row.Summary); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func eventPriorityWhere(q equipment.EventQuery) eventFilter {
	var filter string
	var args []any
	if len(q.Priority) > 0 {
		params := make([]string, len(q.Priority))
		for i, value := range q.Priority {
			params[i] = "?"
			args = append(args, value)
		}
		filter += " AND e.severity IN (" + strings.Join(params, ",") + ")"
	}
	if q.OpenOnly {
		filter += " AND e.state='open'"
	}
	return eventFilter{filter, args}
}

func (s *Store) ListEventDevices(ctx context.Context, company string) ([]equipment.EventDevice, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	rows, err := s.unit.QueryContext(ctx,
		"SELECT id,COALESCE(NULLIF(identity,''),NULLIF(name,''),address,'') AS label "+
			"FROM devices WHERE purged_at='' AND trashed_at='' ORDER BY label COLLATE NOCASE,id")
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	out := []equipment.EventDevice{}
	for rows.Next() {
		var item equipment.EventDevice
		if err = rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, equipment.Unavailable
		}
		out = append(out, item)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return out, equipment.OK
}

func buildEventsWhere(q equipment.EventQuery) eventFilter {
	clauses := []string{
		"NOT (e.kind='PPP_SESSION' AND e.ended_at='')",
		"NOT (e.kind='LOG_GAP' AND e.before_value='' AND e.after_value='')",
	}
	if q.HideGrouped {
		clauses = append(clauses, `NOT EXISTS(SELECT 1 FROM event_records child JOIN event_records parent
			ON parent.event_id=child.parent_id WHERE child.event_id=e.event_id)`)
	}
	args := []any{}
	stamp := "e.sort_at"
	if q.From != "" {
		clauses = append(clauses, stamp+">=?")
		args = append(args, q.From)
	}
	if q.To != "" {
		clauses = append(clauses, stamp+"<=?")
		args = append(args, q.To)
	}
	if q.DeviceID != "" {
		clauses = append(clauses, "e.device_id=?")
		args = append(args, q.DeviceID)
	}
	if kinds := splitEventKinds(q.Kind); len(kinds) == 1 {
		clauses = append(clauses, "e.kind=?")
		args = append(args, kinds[0])
	} else if len(kinds) > 1 {
		holders := make([]string, len(kinds))
		for i, k := range kinds {
			holders[i] = "?"
			args = append(args, k)
		}
		clauses = append(clauses, "e.kind IN ("+strings.Join(holders, ",")+")")
	}
	if q.EventID != "" {
		clauses = append(clauses, "e.event_id=COALESCE((SELECT event_id FROM event_aliases WHERE source_key=?),?)")
		args = append(args, q.EventID, q.EventID)
	}
	if q.Subject != "" {
		clauses = append(clauses, "e.subject=?")
		args = append(args, q.Subject)
	}
	if q.Source != "" {
		clauses = append(clauses, "e.source=?")
		args = append(args, q.Source)
	}
	return eventFilter{strings.Join(clauses, " AND "), args}
}

func splitEventKinds(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		switch k := strings.ToUpper(strings.TrimSpace(p)); k {
		case "":
		case "PORT":
			out = append(out, "PORT_DOWN", "PORT_UP", "PORT_SPEED", "PORT_CHANGE")
		default:
			out = append(out, k)
		}
	}
	return out
}
