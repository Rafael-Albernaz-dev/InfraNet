package storage

import (
	"context"
	"database/sql"
	"fmt"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) SaveVerifiedCPEBind(ctx context.Context, company string, effect equipment.CPEBindEffect) equipment.Code {
	return s.ppWriteEquipment(ctx, company, func(tx *sql.Tx) equipment.Code {
		body, stamp, code := encodeRadioLinkEffect(effect.Link)
		if code != equipment.OK {
			return code
		}
		stamp = fmt.Sprintf("%s:%q:%q:%d", stamp, effect.Device.Address, effect.Device.CredentialID, effect.CredentialRevision)
		// ignored: effect identity is encoded in the stamp.
		_, known, code := ppReceipt(ctx, tx, effect.Operation, stamp)
		if known || code != equipment.OK {
			return code
		}
		if code = validateVerifiedCPEBind(ctx, tx, effect); code != equipment.OK {
			return code
		}
		if code = persistBoundCPE(ctx, tx, effect); code != equipment.OK {
			return code
		}
		if code = enforceCPELinkBlock(ctx, tx, effect.Link); code != equipment.OK {
			return code
		}
		if effect.Link.Scope == equipment.PPScope {
			if code = reconcileCPEOwner(ctx, tx, effect.Link, effect.Device.Address, effect.Reading != nil); code != equipment.OK {
				return code
			}
			if code = writeCPELogin(ctx, tx, effect.Link); code != equipment.OK {
				return code
			}
		}
		return writeRadioLinkEffect(ctx, tx, effect.Link, effect.Operation, stamp, body)
	})
}

func validateVerifiedCPEBind(ctx context.Context, tx *sql.Tx, effect equipment.CPEBindEffect) equipment.Code {
	link, d := effect.Link, effect.Device
	if link.Origin != "manual" || link.CPE != d.ID || d.Role != equipment.RoleCPE || !d.Active {
		return equipment.Invalid
	}
	if link.Scope == equipment.APClientLinkScope {
		if code := validateCPELinkOwner(ctx, tx, link); code != equipment.OK {
			return code
		}
	}
	if code := validateCPEBindRegistration(ctx, tx, effect); code != equipment.OK {
		return code
	}
	if link.Scope == equipment.APClientLinkScope {
		return validateUnassociatedBind(effect)
	}
	sessions, code := queryEnlaceSessions(ctx, tx)
	if code != equipment.OK {
		return code
	}
	proven, code := verifiedBindSession(effect, sessions)
	if code != equipment.OK {
		return code
	}
	return validateAssociatedBindReading(effect, proven)
}

func validateAssociatedBindReading(effect equipment.CPEBindEffect, proven equipment.EnlaceSession) equipment.Code {
	d, link := effect.Device, effect.Link
	if effect.Reading == nil {
		if d.LastAttempt == nil || d.LastAttempt.Code != equipment.RadioCodeRemoteAuthFailed || d.Address != proven.Row.Address {
			return equipment.ObservationIncompatible
		}
	} else if !equipment.AutoTrustConfirmed(link.MAC, effect.Reading.WirelessMAC) || d.Fingerprint == "" {
		return equipment.RadioCodeCPELinkMismatch
	}
	return equipment.OK
}

func validateUnassociatedBind(effect equipment.CPEBindEffect) equipment.Code {
	if effect.Link.Concentrator != effect.Link.AP || effect.Link.Login != "" || effect.Reading == nil {
		return equipment.ObservationIncompatible
	}
	if !equipment.AutoTrustConfirmed(effect.Link.MAC, effect.Reading.WirelessMAC) || effect.Device.Fingerprint == "" {
		return equipment.RadioCodeCPELinkMismatch
	}
	return equipment.OK
}

func verifiedBindSession(effect equipment.CPEBindEffect, sessions []equipment.EnlaceSession) (equipment.EnlaceSession, equipment.Code) {
	if id := effect.Source.Session; id != nil {
		if id.Login != effect.Link.Login || !equipment.AutoTrustConfirmed(id.Caller, effect.Link.MAC) {
			return equipment.EnlaceSession{}, equipment.ObservationIncompatible
		}
		return id.Resolve(effect.Link.Concentrator, sessions)
	}
	proven, ok := equipment.LoginByCaller(effect.Link.MAC, sessions)
	if !ok || !matchesBindSession(effect, proven) {
		return proven, equipment.ObservationIncompatible
	}
	return proven, equipment.OK
}

func matchesBindSession(effect equipment.CPEBindEffect, session equipment.EnlaceSession) bool {
	return session.Concentrator == effect.Link.Concentrator && session.Row.Login == effect.Link.Login &&
		session.Observation == effect.Source.ObservationID && session.Row.ID == effect.Source.RowID
}

func validateCPEBindRegistration(ctx context.Context, tx *sql.Tx, effect equipment.CPEBindEffect) equipment.Code {
	ap := effect.Link.AP
	// ignored: the proof concerns the reading and the stored AP configuration.
	reading, _, code := radioCurrent(ctx, tx, ap)
	if code != equipment.OK {
		return code
	}
	if effect.APProof != nil {
		if reading == nil || equipment.APRegistrationAt(reading) < equipment.APRegistrationAt(effect.APProof) {
			reading = effect.APProof
		}
	} else if reading == nil || reading.ID != effect.Registration {
		return equipment.ObservationIncompatible
	}
	if !equipment.IsAPRegistration(reading) || !equipment.RadioLinkPresent(effect.Link, reading) {
		return equipment.ObservationIncompatible
	}
	var matches int
	const current = `SELECT count(*) FROM devices d JOIN credentials c ON c.id=d.credential_id
 WHERE d.id=? AND d.active=1 AND d.role='ap' AND d.revision=? AND c.revision=?`
	if err := tx.QueryRowContext(ctx, current, ap, reading.Revision, reading.CredentialRevision).Scan(&matches); err != nil {
		return equipment.Unavailable
	}
	if matches != 1 {
		return equipment.Revision
	}
	return equipment.OK
}

func persistBoundCPE(ctx context.Context, tx *sql.Tx, effect equipment.CPEBindEffect) equipment.Code {
	d := effect.Device
	var credential uint64
	if tx.QueryRowContext(ctx, "SELECT revision FROM credentials WHERE id=?", d.CredentialID).Scan(&credential) != nil ||
		credential != effect.CredentialRevision {
		return equipment.Revision
	}
	if code := prepareBoundCPE(ctx, tx, &d); code != equipment.OK {
		return code
	}
	if d.LastAttempt != nil {
		d.LastAttempt.DeviceRevision = d.Revision
	}
	if code := equipment.ValidateDevice(d); code != equipment.OK {
		return code
	}
	if code := persistEquipmentDevice(ctx, tx, d); code != equipment.OK {
		return code
	}
	if err := recordCPEAuthRefusal(ctx, tx, d); err != nil {
		return equipment.Unavailable
	}
	if effect.Reading == nil {
		return equipment.OK
	}
	return persistBoundCPEReading(ctx, tx, d, effect)
}

func prepareBoundCPE(ctx context.Context, tx *sql.Tx, d *equipment.Device) equipment.Code {
	var revision uint64
	var active bool
	var group string
	const current = "SELECT revision,active,group_id FROM devices WHERE id=? AND address=? AND role='cpe'"
	err := tx.QueryRowContext(ctx, current, d.ID, d.Address).Scan(&revision, &active, &group)
	if err == nil {
		if revision != d.Revision || !active {
			return equipment.Revision
		}
		d.Revision++
		d.GroupID = group
		return equipment.OK
	}
	if err != sql.ErrNoRows || d.Revision != 1 {
		return equipment.Revision
	}
	var count int
	if tx.QueryRowContext(ctx, "SELECT count(*) FROM devices").Scan(&count) != nil || count >= equipment.MaxDevices {
		return equipment.Limit
	}
	const duplicate = "SELECT count(*) FROM devices WHERE id=? OR (address=? AND role='cpe')"
	if tx.QueryRowContext(ctx, duplicate, d.ID, d.Address).Scan(&count) != nil || count != 0 {
		return equipment.Revision
	}
	return equipment.OK
}

func persistBoundCPEReading(ctx context.Context, tx *sql.Tx, d equipment.Device, effect equipment.CPEBindEffect) equipment.Code {
	reading := *effect.Reading
	reading.DeviceID, reading.DeviceName, reading.Address = d.ID, d.Name, d.Address
	reading.At, reading.Compatible, reading.Connection = effect.Link.At, true, equipment.PPConnection(d)
	reading.Revision, reading.CredentialRevision = d.Revision, effect.CredentialRevision
	if !validRadioPublication(d, effect.CredentialRevision, &reading) {
		return equipment.Invalid
	}
	body, code := encodeRadioPublication(ctx, tx, d.ID, &reading)
	if code != equipment.OK {
		return code
	}
	profile := &equipment.RadioProfile{DeviceID: d.ID}
	applyRadioProfileContext(profile, &reading, d, effect.CredentialRevision)
	return writeRadioPublication(ctx, tx, d.ID, reading.ID, body, profile)
}
