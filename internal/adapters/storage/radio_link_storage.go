package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
)

func encodeRadioLinkEffect(link equipment.RadioLink) ([]byte, string, equipment.Code) {
	body, err := json.Marshal(link)
	if err != nil || len(body) > 4096 {
		return nil, "", equipment.Invalid
	}
	identity := link
	identity.At, identity.ConfirmedNow = "", false
	canonical, err := json.Marshal(identity)
	if err != nil {
		return nil, "", equipment.Invalid
	}
	return body, "radio-link:" + string(canonical), equipment.OK
}

func readRadioLinkSource(ctx context.Context, tx *sql.Tx,
	link equipment.RadioLink, source equipment.PPInput) (equipment.PPRow, equipment.Code) {
	var body string
	const query = "SELECT r.row_json FROM pppoe_current c JOIN pppoe_row_values r ON r.observation_id=c.observation_id " +
		"WHERE c.device_id=? AND c.observation_id=? AND r.row_id=?"
	if tx.QueryRowContext(ctx, query, link.Concentrator, source.ObservationID, source.RowID).Scan(&body) != nil {
		return equipment.PPRow{}, equipment.ObservationMissing
	}
	var row equipment.PPRow
	if json.Unmarshal([]byte(body), &row) != nil || row.Login != link.Login || row.State == "OFFLINE" {
		return equipment.PPRow{}, equipment.ObservationIncompatible
	}
	return row, equipment.OK
}

func enrollRadioLinkCPE(ctx context.Context, tx *sql.Tx, link equipment.RadioLink, row equipment.PPRow) equipment.Code {
	device := link.NewCPE
	if device == nil {
		return equipment.OK
	}
	if equipment.ValidateDevice(*device) != equipment.OK || device.ID != link.CPE ||
		device.Role != equipment.RoleCPE || device.Address != row.Address || device.Fingerprint != "" {
		return equipment.Invalid
	}
	var duplicate int
	if tx.QueryRowContext(ctx, "SELECT count(*) FROM devices WHERE active=1 AND role='cpe' AND address=?",
		row.Address).Scan(&duplicate) != nil {
		return equipment.Unavailable
	}
	if duplicate > 0 {
		return equipment.ObservationIncompatible
	}
	var count int
	if tx.QueryRowContext(ctx, "SELECT count(*) FROM devices").Scan(&count) != nil || count >= equipment.MaxDevices {
		return equipment.Limit
	}
	var selected string
	const defaultCredential = "SELECT credential_id FROM radio_credential_defaults WHERE class='cpe'"
	if tx.QueryRowContext(ctx, defaultCredential).Scan(&selected) != nil || selected != device.CredentialID {
		return equipment.Revision
	}
	const insert = "INSERT INTO devices(id,name,address,port,transport,credential_id,revision,active,fingerprint,trust_origin,role) " +
		"VALUES(?,?,?,?,?,?,1,1,'','','cpe')"
	if _, err := tx.ExecContext(ctx, insert, device.ID, device.Name, device.Address,
		device.Port, device.Transport, device.CredentialID); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func validateStoredRadioLinkEndpoints(ctx context.Context, tx *sql.Tx,
	link equipment.RadioLink, row equipment.PPRow) equipment.Code {
	var address string
	const query = "SELECT address FROM devices WHERE id=? AND role='cpe'"
	if tx.QueryRowContext(ctx, query, link.CPE).Scan(&address) != nil {
		return equipment.ObservationIncompatible
	}
	var follows int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM cpe_logins WHERE device_id=? AND login=?",
		link.CPE, link.Login).Scan(&follows); err != nil {
		return equipment.Unavailable
	}
	if address != row.Address && follows != 1 {
		return equipment.ObservationIncompatible
	}
	endpoints := [...]struct {
		id       string
		revision uint64
	}{{link.Concentrator, 0}, {link.CPE, link.CPERevision}, {link.AP, link.APRevision}}
	for _, endpoint := range endpoints {
		var revision uint64
		const activeRevision = "SELECT revision FROM devices WHERE id=? AND active=1"
		if tx.QueryRowContext(ctx, activeRevision, endpoint.id).Scan(&revision) != nil ||
			(endpoint.revision != 0 && revision != endpoint.revision) {
			return equipment.Revision
		}
	}
	return equipment.OK
}

func writeRadioLinkEffect(ctx context.Context, tx *sql.Tx, link equipment.RadioLink,
	operation, stamp string, body []byte) equipment.Code {
	if err := recordAPChangedEvent(ctx, tx, link, stamp); err != nil {
		return equipment.Unavailable
	}
	const insert = "INSERT INTO radio_links VALUES(?,?,?,?) ON CONFLICT(concentrator_id,scope,login) DO UPDATE SET body=excluded.body"
	// ignored: Only the SQL error is needed; no result value is consumed.
	if _, err := tx.ExecContext(ctx, insert, link.Concentrator, link.Scope, storedRadioLinkKey(link), string(body)); err != nil {
		return equipment.Unavailable
	}
	if code := inheritCPEGroup(ctx, tx, link); code != equipment.OK {
		return code
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	if _, err := tx.ExecContext(ctx, "INSERT INTO equipment_operations VALUES(?,?,?)", operation, stamp, link.AP); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func storedRadioLinkKey(link equipment.RadioLink) string {
	if link.Scope == equipment.APClientLinkScope {
		return link.MAC
	}
	return link.Login
}

func recordAPChangedEvent(ctx context.Context, tx *sql.Tx, link equipment.RadioLink, stamp string) error {
	if link.AP == "" || link.CPE == "" {
		return nil
	}
	var prevBody string
	err := tx.QueryRowContext(ctx,
		"SELECT body FROM radio_links WHERE concentrator_id=? AND scope=? AND login=?",
		link.Concentrator, link.Scope, link.Login).Scan(&prevBody)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var prev equipment.RadioLink
	if json.Unmarshal([]byte(prevBody), &prev) != nil || prev.AP == "" || prev.AP == link.AP {
		return nil
	}
	beforeName := lookupDeviceDisplayName(ctx, tx, prev.AP)
	afterName := lookupDeviceDisplayName(ctx, tx, link.AP)
	at := link.At
	if at == "" {
		at = stamp
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source) "+
			"VALUES(?,'AP_CHANGED',?,?,?,?,?)",
		link.CPE, link.Login, at, beforeName, afterName, equipment.EventSourceCollector)
	return err
}

func lookupDeviceDisplayName(ctx context.Context, tx *sql.Tx, deviceID string) string {
	var name string
	err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(NULLIF(identity,''),NULLIF(name,''),address,'') FROM devices WHERE id=?",
		deviceID).Scan(&name)
	if err != nil || name == "" {
		return deviceID
	}
	return name
}
