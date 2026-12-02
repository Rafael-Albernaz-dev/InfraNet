package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) PPContextCounts(
	ctx context.Context, company string, in equipment.PPInput,
) (equipment.PPView, equipment.Code) {
	current, groups, code := s.readPPContextGroups(ctx, company, in.DeviceID, in.ObservationID, nil)
	view := equipment.PPView{Current: current}
	if code != equipment.OK || current.ContextOmitted {
		return view, code
	}
	return paginatePPGroups(view, groups, in.Offset)
}

// PPContextGroups reads the groups once for catalog enrichment, which needs every group.
func (s *Store) PPContextGroups(
	ctx context.Context, company, device string, observation *equipment.PPObservation,
) ([]equipment.PPGroup, equipment.Code) {
	// ignored: the unpaged catalog projection needs the groups only.
	_, groups, code := s.readPPContextGroups(ctx, company, device, observation.ID, observation.Rows)
	return groups, code
}

func (s *Store) readPPContextGroups(
	ctx context.Context, company, device, observation string, loaded []equipment.PPRow,
) (*equipment.PPObservation, []equipment.PPGroup, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, nil, equipment.Unavailable
	}
	current, code := ppMeta(ctx, s.unit, device, observation)
	if code != equipment.OK {
		return nil, nil, code
	}
	if current.ContextOmitted {
		return current, nil, equipment.OK
	}
	current.Rows = loaded
	if loaded == nil && !loadPPObservationRows(ctx, s.unit, current) {
		return current, nil, equipment.Unavailable
	}
	window, err := time.Parse(time.RFC3339Nano, current.Provenance.Ended)
	if err != nil {
		return current, nil, equipment.Unavailable
	}
	groups, complete, err := contextPeakGroups(ctx, s.unit, current, window)
	if err != nil {
		return current, nil, equipment.Unavailable
	}
	if complete {
		return current, groups, equipment.OK
	}
	groups, code = queryLivePPContextGroups(ctx, s.unit, observation)
	return current, groups, code
}

func loadPPObservationRows(ctx context.Context, q queryer, o *equipment.PPObservation) bool {
	rows, e := q.QueryContext(
		ctx, "SELECT row_json FROM pppoe_row_values WHERE observation_id=? ORDER BY ordinal", o.ID,
	)
	if e != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var row equipment.PPRow
		if rows.Scan(&raw) != nil || json.Unmarshal([]byte(raw), &row) != nil {
			return false
		}
		o.Rows = append(o.Rows, row)
	}
	return rows.Err() == nil
}

func paginatePPGroups(
	v equipment.PPView, all []equipment.PPGroup, offset int,
) (equipment.PPView, equipment.Code) {
	v.Total = len(all)
	if offset > v.Total {
		return v, equipment.CursorInvalid
	}
	end := min(offset+equipment.PageSize, v.Total)
	v.Groups = all[offset:end]
	v.NextOffset = end
	v.More = end < v.Total
	return v, equipment.OK
}

func queryLivePPContextGroups(
	ctx context.Context, db *sql.DB, observation string,
) ([]equipment.PPGroup, equipment.Code) {
	query := `SELECT COALESCE(json_extract(row_json,'$.context.service'),''),` +
		`json_extract(row_json,'$.context.vlan'),count(*) FROM pppoe_rows ` +
		`WHERE observation_id=? AND COALESCE(json_extract(row_json,'$.state'),'ONLINE')='ONLINE' ` +
		`GROUP BY 1,2 ORDER BY 1,2`
	rows, err := db.QueryContext(ctx, query, observation)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	var groups []equipment.PPGroup
	for rows.Next() {
		var group equipment.PPGroup
		var vlan sql.NullInt64
		if rows.Scan(&group.Service, &vlan, &group.Count) != nil {
			return nil, equipment.Unavailable
		}
		if vlan.Valid {
			n := int(vlan.Int64)
			group.VLAN = &n
		}
		groups = append(groups, group)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return groups, equipment.OK
}
