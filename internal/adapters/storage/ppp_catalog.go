package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
)

func (s *Store) SavePPPCatalog(ctx context.Context, company string, device equipment.Device,
	credential uint64, result *equipment.PPReadResult) equipment.Code {
	if result == nil || result.Scope != equipment.PPPCatalogScope {
		return equipment.Invalid
	}
	entries := []equipment.PPPEntry{}
	for _, row := range result.Rows {
		if row.Entry == nil {
			return equipment.Invalid
		}
		entries = append(entries, *row.Entry)
	}
	body, err := json.Marshal(entries)
	if err != nil || len(body) > equipment.PPPCatalogBytes {
		return equipment.Limit
	}
	save := pppCatalogSave{
		company: company, device: device, credential: credential,
		result: result, entries: entries, body: body,
	}
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		return s.savePPPCatalogTx(ctx, tx, save)
	})
}

type pppCatalogSave struct {
	company    string
	device     equipment.Device
	credential uint64
	result     *equipment.PPReadResult
	entries    []equipment.PPPEntry
	body       []byte
}

func (s *Store) savePPPCatalogTx(ctx context.Context, tx *sql.Tx, save pppCatalogSave) equipment.Code {
	if code := s.verifyMonitoringSaveTarget(ctx, tx, save.company, save.device, save.credential); code != equipment.OK {
		return code
	}
	prevSecrets, hasPrev, err := loadPreviousCatalogSecrets(ctx, tx, save.device.ID)
	if err != nil {
		return equipment.Unavailable
	}
	currSecrets := secretEntriesByLogin(save.entries)
	if hasPrev && len(currSecrets) == 0 && len(prevSecrets) > 0 {
		return equipment.OK
	}
	// ignored: Only the SQL error is needed; the catalog atomically replaces the previous reading.
	_, err = tx.ExecContext(ctx, `INSERT INTO ppp_catalog VALUES(?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET
   at=excluded.at,limited=excluded.limited,body=excluded.body`,
		save.device.ID, save.result.Ended, save.result.CatalogLimited, string(save.body))
	if err != nil {
		return equipment.Unavailable
	}
	if hasPrev {
		diff := secretCatalogDiff{
			deviceID: save.device.ID, endedAt: save.result.Ended, limited: save.result.CatalogLimited,
			prev: prevSecrets, curr: currSecrets,
		}
		if err = reconcileSecretRemovals(ctx, tx, diff); err != nil {
			return equipment.Unavailable
		}
	}
	return equipment.OK
}

// ReadPPPCatalogDevices loads the labels and collection state shared by PPP catalog screens.
func (s *Store) ReadPPPCatalogDevices(ctx context.Context, company string) ([]equipment.Device, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	const query = `SELECT d.id,d.identity,d.address,d.active,d.trashed_at,COALESCE(extra.role,radio.role,d.role),
	 o.id IS NOT NULL,COALESCE(json_extract(o.meta_json,'$.online'),0),
	 COALESCE(json_extract(o.meta_json,'$.offline'),0),COALESCE(json_extract(o.meta_json,'$.count'),0)
	 FROM devices d LEFT JOIN device_inventory_roles extra ON extra.device_id=d.id
	 LEFT JOIN device_radio_roles radio ON radio.device_id=d.id
	 LEFT JOIN pppoe_current c ON c.device_id=d.id AND c.scope=?
	 LEFT JOIN pppoe_observations o ON o.id=c.observation_id
	 WHERE d.purged_at='' ORDER BY d.rowid`
	rows, err := s.unit.QueryContext(ctx, query, equipment.PPScope)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	var devices []equipment.Device
	for rows.Next() {
		var device equipment.Device
		var published bool
		var summary equipment.PPSummary
		var count int
		err := rows.Scan(&device.ID, &device.Identity, &device.Address, &device.Active, &device.TrashedAt, &device.Role,
			&published, &summary.Online, &summary.Offline, &count)
		if err != nil {
			return nil, equipment.Unavailable
		}
		if published && device.Role == equipment.RoleConcentrator {
			if summary.Online == 0 && summary.Offline == 0 {
				summary.Online = count
			}
			device.PPPoE = &summary
		}
		devices = append(devices, device)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return devices, equipment.OK
}

func (s *Store) ReadPPPCatalog(
	ctx context.Context, company, device string,
) ([]equipment.PPPEntry, map[string]string, bool, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	// The read cache belongs to the locked unit, so companies never share it.
	cache := &s.pppReads
	if s.unit == nil || s.unitID != company {
		return nil, nil, false, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, nil, false, equipment.Unavailable
	}
	rows, err := s.unit.QueryContext(ctx, "SELECT device_id,at,limited,body FROM ppp_catalog WHERE (?='' OR device_id=?)", device, device)
	if err != nil {
		return nil, nil, false, equipment.Unavailable
	}
	defer rows.Close()
	cache.selectUnit(s.unit)
	return readCatalogEntries(rows, cache)
}

func readCatalogEntries(rows *sql.Rows, cache *pppReadCache) ([]equipment.PPPEntry, map[string]string, bool, equipment.Code) {
	var catalogs [][]equipment.PPPEntry
	dates := make(map[string]string)
	limited, count := false, 0
	for rows.Next() {
		var id, at, body string
		var capped bool
		if rows.Scan(&id, &at, &capped, &body) != nil {
			return nil, nil, false, equipment.Unavailable
		}
		entries, code := cache.readCatalog(id, body)
		if code != equipment.OK {
			return nil, nil, false, code
		}
		catalogs = append(catalogs, entries)
		count += len(entries)
		dates[id] = at
		limited = limited || capped
	}
	if rows.Err() != nil {
		return nil, nil, false, equipment.Unavailable
	}
	out := make([]equipment.PPPEntry, 0, count)
	for _, catalog := range catalogs {
		for i := range catalog {
			out = append(out, cloneCatalogEntry(catalog[i]))
		}
	}
	return out, dates, limited, equipment.OK
}

func (s *Store) PPPDropsToday(ctx context.Context, company, device, start string) (int, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return 0, equipment.Changed
	}
	if s.checkActive() != nil {
		return 0, equipment.Unavailable
	}
	var n int
	err := s.unit.QueryRowContext(ctx, `SELECT count(*) FROM session_history WHERE device_id=? AND kind='session'
 AND disconnected_at>=? AND disconnected_at<>''`, device, start).Scan(&n)
	if err != nil {
		return 0, equipment.Unavailable
	}
	return n, equipment.OK
}

func (s *Store) PPPRadioLinks(ctx context.Context, company, device string) ([]equipment.RadioLink, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	rows, err := s.unit.QueryContext(ctx, "SELECT body FROM radio_links WHERE concentrator_id=? AND scope=?", device, equipment.PPScope)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	out := []equipment.RadioLink{}
	for rows.Next() {
		var body string
		var link equipment.RadioLink
		if rows.Scan(&body) != nil || json.Unmarshal([]byte(body), &link) != nil {
			return nil, equipment.Unavailable
		}
		out = append(out, link)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return out, equipment.OK
}
