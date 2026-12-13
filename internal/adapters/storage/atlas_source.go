package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"strings"
	"time"
)

type atlasDeviceMeta struct {
	radioRole     equipment.Role
	baseRole      equipment.Role
	inventoryRole equipment.Role
	presenceState string
	wirelessMAC   string
	manufacturer  string
}

func (s *Store) ReadAtlasSource(
	ctx context.Context, company string, since time.Time,
) (atlassync.SourceData, equipment.Code) {
	src, code := s.ReadAtlasInventorySource(ctx, company)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	// ignored: ReadAtlasSource only needs the catalog entries for MarkBlocked.
	catalog, _, _, code := s.ReadPPPCatalog(ctx, company, "")
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	sessions, code := s.loadAtlasConcentratorSessions(ctx, company, src.Devices)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	apReadings, code := s.RadioAPReadings(ctx, company)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	events, code := s.loadAtlasEvents(ctx, company, since)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	src.PPPCatalog, src.ConcentratorSessions, src.APReadings, src.Events = catalog, sessions, apReadings, events
	return src, equipment.OK
}

func (s *Store) ReadAtlasInventorySource(ctx context.Context, company string) (atlassync.SourceData, equipment.Code) {
	state, code := s.ReadEquipment(ctx, company)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	meta, code := s.loadAtlasDeviceMeta(ctx, company)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	var links []equipment.RadioLink
	for _, d := range state.Devices {
		if d.TrashedAt != "" || d.Role != equipment.RoleConcentrator {
			continue
		}
		devLinks, code := s.PPPRadioLinks(ctx, company, d.ID)
		if code != equipment.OK {
			return atlassync.SourceData{}, code
		}
		links = append(links, devLinks...)
	}
	ifaceAPs, code := s.InterfaceAPs(ctx, company)
	if code != equipment.OK {
		return atlassync.SourceData{}, code
	}
	return atlassync.SourceData{
		Devices: buildAtlasDeviceRecords(state.Devices, meta), Groups: state.Groups, RadioLinks: links, InterfaceAPs: ifaceAPs,
	}, equipment.OK
}

func buildAtlasDeviceRecords(devices []equipment.Device, meta map[string]atlasDeviceMeta) []atlassync.DeviceRecord {
	out := make([]atlassync.DeviceRecord, 0, len(devices))
	for _, d := range devices {
		m := meta[d.ID]
		out = append(out, atlassync.DeviceRecord{
			Device:        d,
			RadioRole:     m.radioRole,
			BaseRole:      m.baseRole,
			InventoryRole: m.inventoryRole,
			PresenceState: m.presenceState,
			WirelessMAC:   m.wirelessMAC,
			Manufacturer:  m.manufacturer,
		})
	}
	return out
}

func (s *Store) loadAtlasDeviceMeta(ctx context.Context, company string) (map[string]atlasDeviceMeta, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	const query = `SELECT d.id, COALESCE(radio.role,''), COALESCE(d.role,''), COALESCE(extra.role,''),
		COALESCE(p.state,''), r.body
		FROM devices d
		LEFT JOIN device_radio_roles radio ON radio.device_id=d.id
		LEFT JOIN device_inventory_roles extra ON extra.device_id=d.id
		LEFT JOIN device_presence p ON p.device_id=d.id AND p.address=d.address
		LEFT JOIN radio_current r ON r.device_id=d.id
		WHERE d.purged_at=''`
	rows, err := s.unit.QueryContext(ctx, query)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	out := make(map[string]atlasDeviceMeta)
	for rows.Next() {
		var id, radioRole, baseRole, invRole, presState string
		var radioBody sql.NullString
		if err = rows.Scan(&id, &radioRole, &baseRole, &invRole, &presState, &radioBody); err != nil {
			return nil, equipment.Unavailable
		}
		m := atlasDeviceMeta{
			radioRole:     equipment.Role(radioRole),
			baseRole:      equipment.Role(baseRole),
			inventoryRole: equipment.Role(invRole),
			presenceState: presState,
		}
		if radioBody.Valid && radioBody.String != "" {
			var parsed struct {
				Manufacturer string `json:"manufacturer"`
				WirelessMAC  string `json:"wireless_mac"`
			}
			// ignored: malformed optional radio metadata must not block atlas preview.
			if json.Unmarshal([]byte(radioBody.String), &parsed) == nil {
				m.manufacturer = parsed.Manufacturer
				m.wirelessMAC = parsed.WirelessMAC
			}
		}
		out[id] = m
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return out, equipment.OK
}

func (s *Store) loadAtlasConcentratorSessions(
	ctx context.Context, company string, devices []atlassync.DeviceRecord,
) ([]atlassync.ConcentratorSessionBatch, equipment.Code) {
	var batches []atlassync.ConcentratorSessionBatch
	for _, rec := range devices {
		d := rec.Device
		if d.TrashedAt != "" || d.Role != equipment.RoleConcentrator {
			continue
		}
		cur, code := s.PPCurrent(ctx, company, d.ID)
		if code != equipment.OK {
			return nil, code
		}
		if cur.Current != nil && cur.Current.ID != "" {
			obs, obsCode := s.PPPCatalogObservation(ctx, company, d.ID, cur.Current.ID)
			if obsCode != equipment.OK {
				return nil, obsCode
			}
			if obs != nil {
				batches = append(batches, atlassync.ConcentratorSessionBatch{
					ConcentratorID: d.ID,
					ObservedAt:     obs.Provenance.Ended,
					Rows:           obs.Rows,
				})
			}
		}
	}
	return batches, equipment.OK
}

func (s *Store) ReadAtlasEvents(ctx context.Context, company string, since time.Time) ([]equipment.EventRow, equipment.Code) {
	return s.loadAtlasEvents(ctx, company, since)
}

func (s *Store) loadAtlasEvents(ctx context.Context, company string, since time.Time) ([]equipment.EventRow, equipment.Code) {
	allowed := atlassync.AllowedEventKinds()
	kinds := make([]string, len(allowed))
	for i, k := range allowed {
		kinds[i] = string(k)
	}
	kindCSV := strings.Join(kinds, ",")
	from := since.UTC().Format(time.RFC3339)
	var all []equipment.EventRow
	for offset := 0; ; offset += equipment.EventMaxLimit {
		page, total, code := s.ListEvents(ctx, company, equipment.EventQuery{
			From:   from,
			Kind:   kindCSV,
			Offset: offset,
			Limit:  equipment.EventMaxLimit,
		})
		if code != equipment.OK {
			return nil, code
		}
		all = append(all, page...)
		if len(page) == 0 || len(all) >= total {
			break
		}
	}
	gaps, code := s.loadAtlasSessionGaps(ctx, company, from)
	if code != equipment.OK {
		return nil, code
	}
	return append(all, gaps...), equipment.OK
}

// Atlas v1 already publishes collection gaps. They remain a projection of
// session history for the receiver, independent of the user event ledger.
func (s *Store) loadAtlasSessionGaps(ctx context.Context, company, from string) ([]equipment.EventRow, equipment.Code) {
	path, code := s.resolveCompanyReadPath(ctx, company)
	if code != equipment.OK {
		return nil, code
	}
	db, err := openReadOnlyCompanyDB(path)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT device_id,login,connected_at,disconnected_at,reason
		FROM session_history WHERE kind='gap' AND COALESCE(NULLIF(disconnected_at,''),connected_at)>=?`, from)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	var out []equipment.EventRow
	for rows.Next() {
		row := equipment.EventRow{Kind: string(atlassync.EventCollectionGap), Source: equipment.EventSourceCollector, Count: 1}
		if err := rows.Scan(&row.DeviceID, &row.Subject, &row.Started, &row.Ended, &row.Reason); err != nil {
			return nil, equipment.Unavailable
		}
		out = append(out, row)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return out, equipment.OK
}
