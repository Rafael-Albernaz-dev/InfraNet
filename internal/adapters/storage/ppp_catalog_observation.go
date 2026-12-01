package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
)

func (s *Store) PPPCatalogObservation(ctx context.Context, company, device, id string) (*equipment.PPObservation, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	o, code := ppMeta(ctx, s.unit, device, id)
	if code != equipment.OK {
		return nil, code
	}
	rows, err := s.unit.QueryContext(ctx, `SELECT r.row_json,r.row_id,r.login,COALESCE(r.address,''),COALESCE(r.caller_id,''),
 COALESCE(ap.name,''),COALESCE(json_extract(r.row_json,'$.sample_shared')=1,0)
 FROM pppoe_rows r
 LEFT JOIN radio_links l ON l.concentrator_id=? AND l.scope=? AND l.login=r.login
 LEFT JOIN devices ap ON ap.id=json_extract(l.body,'$.ap_id')
 WHERE r.observation_id=? ORDER BY r.ordinal`, device, equipment.PPScope, id)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	if code := readCatalogObservationRows(rows, o); code != equipment.OK {
		return nil, code
	}
	return o, equipment.OK
}

func readCatalogObservationRows(rows *sql.Rows, o *equipment.PPObservation) equipment.Code {
	online := make(map[string]int)
	first := len(o.Rows)
	for rows.Next() {
		row, code := scanCatalogObservationRow(rows, o.Provenance.Sample)
		if code != equipment.OK {
			return equipment.Unavailable
		}
		if len(o.Rows) == equipment.PPMaxRows {
			return equipment.Limit
		}
		if row.State == "ONLINE" {
			online[row.Login]++
		}
		o.Rows = append(o.Rows, row)
	}
	if rows.Err() != nil || len(o.Rows) != o.Count {
		return equipment.Unavailable
	}
	for i := first; i < len(o.Rows); i++ {
		row := &o.Rows[i]
		if row.Login != "" && row.State != "OFFLINE" {
			row.Duplicates = online[row.Login]
		}
		if row.State == "" {
			row.State = "ONLINE"
		}
	}
	return equipment.OK
}

func scanCatalogObservationRow(rows *sql.Rows, sample equipment.PPInterval) (equipment.PPRow, equipment.Code) {
	var wire struct {
		equipment.PPRow
		State      *string `json:"state"`
		Duplicates *int    `json:"duplicates"`
	}
	var raw []byte
	var id, login, address, caller, ap string
	var shared bool
	if rows.Scan(&raw, &id, &login, &address, &caller, &ap, &shared) != nil || json.Unmarshal(raw, &wire) != nil {
		return equipment.PPRow{}, equipment.Unavailable
	}
	// These columns are authoritative in pppoe_row_values, including for compact observations.
	row := wire.PPRow
	row.ID, row.Login, row.Address, row.Caller = id, login, address, caller
	row.LinkedAPName, row.LinkedDeviceName = ap, ""
	row.State, row.Duplicates = "ONLINE", 1
	if wire.State != nil {
		row.State = *wire.State
	}
	if wire.Duplicates != nil {
		row.Duplicates = *wire.Duplicates
	}
	if shared {
		row.Sample = sample
	}
	return row, equipment.OK
}
