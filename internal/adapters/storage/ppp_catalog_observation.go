package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
)

func (s *Store) PPPCatalogObservation(ctx context.Context, company, device, id string) (*equipment.PPObservation, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	// The read cache belongs to the locked unit, so companies never share it.
	cache := &s.pppReads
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
	aps, code := catalogObservationAPs(ctx, s.unit, device)
	if code != equipment.OK {
		return nil, code
	}
	cache.selectUnit(s.unit)
	stored, code := cache.readObservation(ctx, s.unit, device, o)
	if code != equipment.OK {
		return nil, code
	}
	o.Rows = copyCatalogObservationRows(stored, aps)
	return o, equipment.OK
}

func loadCatalogObservationRows(ctx context.Context, db *sql.DB, o *equipment.PPObservation) equipment.Code {
	rows, err := db.QueryContext(ctx, `SELECT row_json,row_id,login,COALESCE(address,''),COALESCE(caller_id,''),
 COALESCE(json_extract(row_json,'$.sample_shared')=1,0)
 FROM pppoe_rows WHERE observation_id=? ORDER BY ordinal`, o.ID)
	if err != nil {
		return equipment.Unavailable
	}
	defer rows.Close()
	o.Rows = make([]equipment.PPRow, 0, min(max(0, o.Count), equipment.PPMaxRows))
	return readCatalogObservationRows(rows, o)
}

func catalogObservationAPs(ctx context.Context, db *sql.DB, device string) (map[string]string, equipment.Code) {
	rows, err := db.QueryContext(ctx, `SELECT l.login,COALESCE(ap.name,'') FROM radio_links l
 LEFT JOIN devices ap ON ap.id=json_extract(l.body,'$.ap_id')
 WHERE l.concentrator_id=? AND l.scope=?`, device, equipment.PPScope)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	aps := make(map[string]string)
	for rows.Next() {
		var login, name string
		if rows.Scan(&login, &name) != nil {
			return nil, equipment.Unavailable
		}
		aps[login] = name
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return aps, equipment.OK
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
	var id, login, address, caller string
	var shared bool
	if rows.Scan(&raw, &id, &login, &address, &caller, &shared) != nil || json.Unmarshal(raw, &wire) != nil {
		return equipment.PPRow{}, equipment.Unavailable
	}
	// These columns are authoritative in pppoe_row_values, including for compact observations.
	row := wire.PPRow
	row.ID, row.Login, row.Address, row.Caller = id, login, address, caller
	row.LinkedDeviceName = ""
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
