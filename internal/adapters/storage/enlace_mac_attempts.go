package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
)

const (
	enlaceMACBudget                 = 2
	enlaceMACRunning equipment.Code = "RUNNING"
)

func (s *Store) ClaimEnlaceMACAttempt(ctx context.Context, company string, effect equipment.CPEBindEffect) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		mac, valid := equipment.RadioMAC(effect.Link.MAC)
		at, err := time.Parse(time.RFC3339Nano, effect.Link.At)
		if !valid || err != nil {
			return equipment.Invalid
		}
		if code := currentEnlaceMACCredential(ctx, tx, effect); code != equipment.OK {
			return code
		}
		if code := enlaceMACBudgetAvailable(ctx, tx, mac, at, effect.CredentialRevision); code != equipment.OK {
			return code
		}
		if code := validateEnlaceMACSource(ctx, tx, effect); code != equipment.OK {
			return code
		}
		const query = "INSERT INTO enlace_mac_attempts VALUES(?,?,?,?,?)"
		// ignored: a duplicate operation cannot consume a second slot.
		if _, err = tx.ExecContext(ctx, query, effect.Operation, mac, at.UnixNano(), enlaceMACRunning, effect.CredentialRevision); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}

func currentEnlaceMACCredential(ctx context.Context, tx *sql.Tx, effect equipment.CPEBindEffect) equipment.Code {
	const query = `SELECT EXISTS(SELECT 1 FROM radio_credential_defaults d JOIN credentials c ON c.id=d.credential_id
WHERE d.class='cpe' AND c.id=? AND c.revision=?)`
	var current bool
	if tx.QueryRowContext(ctx, query, effect.Device.CredentialID, effect.CredentialRevision).Scan(&current) != nil {
		return equipment.Unavailable
	}
	if !current {
		return equipment.Revision
	}
	return equipment.OK
}

func enlaceMACBudgetAvailable(ctx context.Context, tx *sql.Tx, mac string, at time.Time, revision uint64) equipment.Code {
	const refused = `SELECT EXISTS(SELECT 1 FROM enlace_mac_refusals r JOIN credentials c ON c.id=r.credential_id
WHERE r.wlan_mac=? AND r.credential_revision=c.revision)`
	var denied bool
	if tx.QueryRowContext(ctx, refused, mac).Scan(&denied) != nil {
		return equipment.Unavailable
	}
	if denied {
		return equipment.RadioCodeRemoteAuthFailed
	}
	var count int
	var pending bool
	const attempts = `SELECT count(*),COALESCE(MAX(result_code=? AND credential_revision=?),0)
FROM enlace_mac_attempts WHERE wlan_mac=? AND attempted_at>?`
	if tx.QueryRowContext(ctx, attempts, enlaceMACRunning, revision, mac, at.Add(-24*time.Hour).UnixNano()).Scan(&count, &pending) != nil {
		return equipment.Unavailable
	}
	if count >= enlaceMACBudget || pending {
		return equipment.Limit
	}
	return equipment.OK
}

func (s *Store) RecordEnlaceMACAttempt(ctx context.Context, company string, effect equipment.CPEBindEffect,
	outcome equipment.Code,
) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		mac, valid := equipment.RadioMAC(effect.Link.MAC)
		if !valid {
			return equipment.Invalid
		}
		const result = "UPDATE enlace_mac_attempts SET result_code=? WHERE operation_id=? AND wlan_mac=? AND result_code=?"
		res, err := tx.ExecContext(ctx, result, outcome, effect.Operation, mac, enlaceMACRunning)
		if err != nil {
			return equipment.Unavailable
		}
		count, err := res.RowsAffected()
		if err != nil {
			return equipment.Unavailable
		}
		if count == 0 || outcome != equipment.RadioCodeRemoteAuthFailed {
			return equipment.OK
		}
		const refusal = `INSERT INTO enlace_mac_refusals VALUES(?,?,?) ON CONFLICT(wlan_mac)
DO UPDATE SET credential_id=excluded.credential_id,credential_revision=excluded.credential_revision`
		// ignored: the refusal and its event are committed with the attempt result.
		if _, err = tx.ExecContext(ctx, refusal, mac, effect.Device.CredentialID, effect.CredentialRevision); err != nil {
			return equipment.Unavailable
		}
		return persistEquipmentEvents(ctx, tx, []equipment.EventRow{{
			DeviceID: effect.Link.AP, Kind: equipment.EventCPEAuthRefused, Subject: "Senha recusada",
			Started: effect.Link.At, Source: equipment.EventSourceCollector,
		}})
	})
}

func (s *Store) PruneEnlaceMACAttempts(ctx context.Context, company string, now time.Time) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		const expired = "DELETE FROM enlace_mac_attempts WHERE attempted_at<?"
		// ignored: only persistence of retention is relevant to the round.
		if _, err := tx.ExecContext(ctx, expired, now.Add(-7*24*time.Hour).UnixNano()); err != nil {
			return equipment.Unavailable
		}
		// Refusal is active credential state, independent of retention of attempt history.
		const old = `DELETE FROM enlace_mac_refusals WHERE NOT EXISTS(
SELECT 1 FROM credentials c WHERE c.id=credential_id AND c.revision=credential_revision)`
		// ignored: only persistence of retention is relevant to the round.
		if _, err := tx.ExecContext(ctx, old); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}
