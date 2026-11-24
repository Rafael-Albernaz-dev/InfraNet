package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) SaveEnlaceMACLink(ctx context.Context, company string, effect equipment.CPEBindEffect) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		link := effect.Link
		body, stamp, code := encodeRadioLinkEffect(link)
		if code != equipment.OK {
			return code
		}
		// ignored: the receipt is keyed by the operation and encoded link.
		_, known, code := ppReceipt(ctx, tx, effect.Operation, stamp)
		if known || code != equipment.OK {
			return code
		}
		if code = validateEnlaceMACLink(ctx, tx, effect); code != equipment.OK {
			return code
		}
		if code = removeStaleMACLink(ctx, tx, link); code != equipment.OK {
			return code
		}
		if code = validateCPELinkOwner(ctx, tx, link); code != equipment.OK {
			return code
		}
		if code = persistBoundCPE(ctx, tx, effect); code != equipment.OK {
			return code
		}
		if code = writeCPELogin(ctx, tx, link); code != equipment.OK {
			return code
		}
		if code = writeRadioLinkEffect(ctx, tx, link, effect.Operation, stamp, body); code != equipment.OK {
			return code
		}
		return persistEquipmentEvents(ctx, tx, []equipment.EventRow{{
			DeviceID: link.CPE, Kind: equipment.EventCPELinkedByMAC, Started: link.At,
			After:  "visto no AP " + lookupDeviceDisplayName(ctx, tx, link.AP),
			Source: equipment.EventSourceCollector,
		}})
	})
}

func validateEnlaceMACLink(ctx context.Context, tx *sql.Tx, effect equipment.CPEBindEffect) equipment.Code {
	link, d := effect.Link, effect.Device
	if effect.Reading == nil || link.CPE != d.ID || link.Scope != equipment.PPScope || !d.Active || d.Role != equipment.RoleCPE {
		return equipment.Invalid
	}
	if code := validateEnlaceMACSource(ctx, tx, effect); code != equipment.OK {
		return code
	}
	sessions, code := queryEnlaceSessions(ctx, tx)
	if code != equipment.OK {
		return code
	}
	verified, code := verifiedBindSession(effect, sessions)
	if code != equipment.OK {
		return code
	}
	if d.Address != verified.Row.Address {
		return equipment.ObservationIncompatible
	}
	return validateAssociatedBindReading(effect, verified)
}

func validateEnlaceMACSource(ctx context.Context, tx *sql.Tx, effect equipment.CPEBindEffect) equipment.Code {
	link := effect.Link
	if link.Origin != equipment.LinkOriginMAC || effect.Source.Session == nil || effect.Registration == "" {
		return equipment.Invalid
	}
	if code := validateEnlaceMACBlock(ctx, tx, link); code != equipment.OK {
		return code
	}
	var mapped bool
	const mapping = "SELECT EXISTS(SELECT 1 FROM ppp_interface_aps WHERE concentrator_id=? AND interface=?)"
	if tx.QueryRowContext(ctx, mapping, link.Concentrator, link.PPPInterface).Scan(&mapped) != nil {
		return equipment.Unavailable
	}
	if mapped {
		return equipment.Revision
	}
	// ignored: the AP display profile is irrelevant to registration proof.
	reading, _, code := radioCurrent(ctx, tx, link.AP)
	if code != equipment.OK {
		return code
	}
	if !equipment.IsAPRegistration(reading) || !equipment.RadioLinkPresent(link, reading) {
		return equipment.ObservationIncompatible
	}
	at, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(reading))
	now, clockErr := time.Parse(time.RFC3339Nano, link.At)
	if err != nil || clockErr != nil || now.Before(at) || now.Sub(at) > equipment.EnlaceMACMaxAge {
		return equipment.ObservationIncompatible
	}
	return validateEnlaceMACAPRevision(ctx, tx, link.AP, reading)
}

func validateEnlaceMACAPRevision(ctx context.Context, tx *sql.Tx, ap string, reading *equipment.RadioReading) equipment.Code {
	var current bool
	const query = `SELECT EXISTS(SELECT 1 FROM devices d JOIN credentials c ON c.id=d.credential_id
LEFT JOIN device_radio_roles role ON role.device_id=d.id WHERE d.id=? AND d.active=1
AND COALESCE(role.role,d.role)='ap' AND d.revision=? AND c.revision=?)`
	if tx.QueryRowContext(ctx, query, ap, reading.Revision, reading.CredentialRevision).Scan(&current) != nil {
		return equipment.Unavailable
	}
	if !current {
		return equipment.Revision
	}
	return equipment.OK
}

func removeStaleMACLink(ctx context.Context, tx *sql.Tx, link equipment.RadioLink) equipment.Code {
	var body string
	const row = " WHERE concentrator_id=? AND scope=? AND login=?"
	err := tx.QueryRowContext(ctx, "SELECT body FROM radio_links"+row, link.Concentrator, link.Scope, link.Login).Scan(&body)
	if err == sql.ErrNoRows {
		return equipment.OK
	}
	var previous equipment.RadioLink
	if err != nil || json.Unmarshal([]byte(body), &previous) != nil {
		return equipment.Unavailable
	}
	if previous.Origin != equipment.LinkOriginMAC || equipment.AutoTrustConfirmed(previous.MAC, link.MAC) {
		return equipment.Revision
	}
	// ignored: a stale link has already been checked within this transaction.
	if _, err = tx.ExecContext(ctx, "DELETE FROM radio_links"+row, link.Concentrator, link.Scope, link.Login); err != nil {
		return equipment.Unavailable
	}
	if previous.CPE == link.CPE {
		return equipment.OK
	}
	// ignored: an old CPE may already have stopped following the login.
	if _, err = tx.ExecContext(ctx, "DELETE FROM cpe_logins WHERE device_id=? AND login=?", previous.CPE, link.Login); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func validateEnlaceMACBlock(ctx context.Context, tx *sql.Tx, link equipment.RadioLink) equipment.Code {
	var blocked bool
	const query = `SELECT EXISTS(SELECT 1 FROM cpe_link_blocks b LEFT JOIN radio_current r ON r.device_id=b.cpe_id
WHERE b.concentrator_id=? AND b.login=? AND (b.cpe_id=? OR upper(json_extract(r.body,'$.wireless_mac'))=?))`
	if tx.QueryRowContext(ctx, query, link.Concentrator, link.Login, link.CPE, link.MAC).Scan(&blocked) != nil {
		return equipment.Unavailable
	}
	if blocked {
		return equipment.RadioCodeLinkUnconfirmed
	}
	return equipment.OK
}
