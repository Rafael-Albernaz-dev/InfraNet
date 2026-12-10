package storage

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"strings"
)

func (s *Store) ListEvents(
	ctx context.Context, company string, q equipment.EventQuery,
) ([]equipment.EventRow, int, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return nil, 0, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, 0, equipment.Unavailable
	}
	where, args := buildEventsWhere(q)
	var total int
	if err := s.unit.QueryRowContext(ctx, "SELECT COUNT(*) FROM events e WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, equipment.Unavailable
	}
	limit := q.Limit
	if limit <= 0 || limit > equipment.EventMaxLimit {
		limit = equipment.EventMaxLimit
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.unit.QueryContext(ctx,
		"SELECT e.device_id,COALESCE(NULLIF(d.identity,''),NULLIF(d.name,''),d.address,''),"+
			"e.kind,e.subject,e.started_at,e.ended_at,e.before_value,e.after_value,e.reason,e.source,e.count "+
			"FROM events e LEFT JOIN devices d ON d.id=e.device_id WHERE "+where+
			" ORDER BY COALESCE(NULLIF(e.ended_at,''),e.started_at) DESC,e.started_at DESC LIMIT ? OFFSET ?",
		queryArgs...)
	if err != nil {
		return nil, 0, equipment.Unavailable
	}
	defer rows.Close()
	out := []equipment.EventRow{}
	for rows.Next() {
		var row equipment.EventRow
		if err = rows.Scan(&row.DeviceID, &row.Device, &row.Kind, &row.Subject,
			&row.Started, &row.Ended, &row.Before, &row.After, &row.Reason, &row.Source, &row.Count); err != nil {
			return nil, 0, equipment.Unavailable
		}
		out = append(out, row)
	}
	if rows.Err() != nil {
		return nil, 0, equipment.Unavailable
	}
	return out, total, equipment.OK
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

func buildEventsWhere(q equipment.EventQuery) (string, []any) {
	clauses := []string{
		"NOT (e.kind='PPP_SESSION' AND e.ended_at='')",
		"NOT (e.kind='LOG_GAP' AND e.before_value='' AND e.after_value='')",
	}
	args := []any{}
	stamp := "COALESCE(NULLIF(e.ended_at,''),e.started_at)"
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
	if q.Source != "" {
		clauses = append(clauses, "e.source=?")
		args = append(args, q.Source)
	}
	return strings.Join(clauses, " AND "), args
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
