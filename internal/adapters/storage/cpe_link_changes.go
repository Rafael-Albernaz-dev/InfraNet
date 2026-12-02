package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"infradesktop/internal/modules/equipment"
)

const cpeLinkOwner = "concentrator_id=? AND scope=? AND login=? AND json_extract(body,'$.cpe_id')=?"

func validateCPELinkOwner(ctx context.Context, tx *sql.Tx, link equipment.RadioLink) equipment.Code {
	const conflicts = `SELECT count(*) FROM radio_links WHERE
 (json_extract(body,'$.cpe_id')=? OR (concentrator_id=? AND scope=? AND login=?)) AND NOT (` + cpeLinkOwner + `)`
	var count int
	key := storedRadioLinkKey(link)
	if err := tx.QueryRowContext(ctx, conflicts, link.CPE, link.Concentrator, link.Scope, key,
		link.Concentrator, link.Scope, key, link.CPE).Scan(&count); err != nil {
		return equipment.Unavailable
	}
	if count != 0 {
		return equipment.Revision
	}
	return equipment.OK
}

func (s *Store) UnlinkCPE(ctx context.Context, company string, request equipment.CPEUnlink) equipment.Code {
	return s.ppWriteEquipment(ctx, company, func(tx *sql.Tx) equipment.Code {
		pair := request.Pair
		scope := equipment.PPScope
		if request.Scope == equipment.APClientLinkScope {
			scope = request.Scope
		}
		stamp := fmt.Sprintf("cpe-unlink:%q:%q:%q:%d", pair.Concentrator, pair.Login, pair.CPE, request.Revision)
		stamp += ":" + scope
		if request.Deactivate {
			stamp += ":deactivate"
		}
		// ignored: the stamp uniquely identifies this pair and revision.
		_, known, code := ppReceipt(ctx, tx, request.Operation, stamp)
		if known || code != equipment.OK {
			return code
		}
		if code = advanceCPELinkRevision(ctx, tx, pair.CPE, request.Revision); code != equipment.OK {
			return code
		}
		if code = deleteLinkedCPEPair(ctx, tx, pair, scope); code != equipment.OK {
			return code
		}
		if code = deactivateUnlinkedCPE(ctx, tx, request); code != equipment.OK {
			return code
		}
		// ignored: the same pair may already be blocked in a repaired database.
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO cpe_link_blocks VALUES(?,?,?)",
			pair.Concentrator, pair.Login, pair.CPE); err != nil {
			return equipment.Unavailable
		}
		// ignored: the insert result is not needed for a text operation ID.
		if _, err := tx.ExecContext(ctx, "INSERT INTO equipment_operations VALUES(?,?,?)",
			request.Operation, stamp, pair.CPE); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}

func deactivateUnlinkedCPE(ctx context.Context, tx *sql.Tx, request equipment.CPEUnlink) equipment.Code {
	if !request.Deactivate {
		return equipment.OK
	}
	result, err := tx.ExecContext(ctx, "UPDATE devices SET active=0 WHERE id=? AND revision=?",
		request.Pair.CPE, request.Revision+1)
	return oneCPELinkChange(result, err)
}

func deleteCPEPair(ctx context.Context, tx *sql.Tx, pair equipment.LinkBlock) equipment.Code {
	return deleteLinkedCPEPair(ctx, tx, pair, equipment.PPScope)
}

func deleteLinkedCPEPair(ctx context.Context, tx *sql.Tx, pair equipment.LinkBlock, scope string) equipment.Code {
	result, err := tx.ExecContext(ctx, "DELETE FROM radio_links WHERE "+cpeLinkOwner,
		pair.Concentrator, scope, pair.Login, pair.CPE)
	if code := oneCPELinkChange(result, err); code != equipment.OK {
		return code
	}
	if scope == equipment.APClientLinkScope {
		return equipment.OK
	}
	// ignored: links created before cpe_logins may have no row to remove.
	if _, err = tx.ExecContext(ctx, "DELETE FROM cpe_logins WHERE device_id=? AND login=?", pair.CPE, pair.Login); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func advanceCPELinkRevision(ctx context.Context, tx *sql.Tx, cpe string, revision uint64) equipment.Code {
	const revise = "UPDATE devices SET revision=revision+1 WHERE id=? AND revision=? AND role='cpe' AND active=1"
	result, err := tx.ExecContext(ctx, revise, cpe, revision)
	if code := oneCPELinkChange(result, err); code != equipment.OK {
		return code
	}
	if err := preserveDeviceReadings(ctx, tx, cpe, revision, revision+1); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func oneCPELinkChange(result sql.Result, err error) equipment.Code {
	if err != nil {
		return equipment.Unavailable
	}
	n, err := result.RowsAffected()
	if err != nil {
		return equipment.Unavailable
	}
	if n != 1 {
		return equipment.Revision
	}
	return equipment.OK
}

func (s *Store) CorrectCPELink(ctx context.Context, company string, request equipment.CPELinkCorrection) equipment.Code {
	return s.ppWriteEquipment(ctx, company, func(tx *sql.Tx) equipment.Code {
		old, next := request.Previous, request.Next
		stamp := fmt.Sprintf("link-switch:%q:%q:%q:%q:%q:%d",
			old.CPE, old.Concentrator, old.Login, next.Concentrator, next.Login, request.Revision)
		if request.ManualOperation != "" {
			// ignored: the receipt's stamp identifies both links.
			_, known, code := ppReceipt(ctx, tx, request.ManualOperation, stamp)
			if known || code != equipment.OK {
				return code
			}
		}
		if code := validateCPELinkCorrection(ctx, tx, request); code != equipment.OK {
			return code
		}
		pair := equipment.LinkBlock{Concentrator: old.Concentrator, Login: old.Login, CPE: old.CPE}
		if code := deleteCPEPair(ctx, tx, pair); code != equipment.OK {
			return code
		}
		if code := advanceCPELinkRevision(ctx, tx, next.CPE, request.Revision); code != equipment.OK {
			return code
		}
		if code := writeCPELogin(ctx, tx, next); code != equipment.OK {
			return code
		}
		body, err := json.Marshal(next)
		if err != nil {
			return equipment.Invalid
		}
		// ignored: the complete association is identified by its natural key.
		if _, err = tx.ExecContext(ctx, "INSERT INTO radio_links VALUES(?,?,?,?)",
			next.Concentrator, next.Scope, next.Login, string(body)); err != nil {
			return equipment.Unavailable
		}
		if code := inheritCPEGroup(ctx, tx, next); code != equipment.OK {
			return code
		}
		if request.ManualOperation != "" {
			const receipt = "INSERT INTO equipment_operations VALUES(?,?,?)"
			// ignored: text operation ID supplied by the user action.
			if _, err := tx.ExecContext(ctx, receipt, request.ManualOperation, stamp, next.CPE); err != nil {
				return equipment.Unavailable
			}
		}
		return recordCPELinkCorrection(ctx, tx, old, next)
	})
}

func recordCPELinkCorrection(ctx context.Context, tx *sql.Tx, old, next equipment.RadioLink) equipment.Code {
	const clearMismatch = "UPDATE devices SET last_attempt=NULL WHERE id=? AND json_extract(last_attempt,'$.identity_mismatch')=?"
	// ignored: the mismatch notice may have had no separate access attempt.
	if _, err := tx.ExecContext(ctx, clearMismatch, next.CPE, equipment.CPEIdentityMismatchLink); err != nil {
		return equipment.Unavailable
	}
	const event = "INSERT INTO device_events(device_id,kind,subject,at,before_value,after_value,source) VALUES(?,?,?,?,?,?,?)"
	// ignored: the event is committed with the association and has no generated ID.
	if _, err := tx.ExecContext(ctx, event, next.CPE, equipment.EventCPELinkCorrected, "Vínculo corrigido", next.At,
		old.Login, next.Login, equipment.EventSourceCollector); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func validateCPELinkCorrection(ctx context.Context, tx *sql.Tx, request equipment.CPELinkCorrection) equipment.Code {
	old, next := request.Previous, request.Next
	if old.CPE != next.CPE || old.Scope != equipment.PPScope || next.Scope != equipment.PPScope ||
		(old.Concentrator == next.Concentrator && old.Login == next.Login) {
		return equipment.Invalid
	}
	if code := validateStoredCPEProof(ctx, tx, request); code != equipment.OK {
		return code
	}
	return validateCPECorrectionOwnership(ctx, tx, request)
}

func validateStoredCPEProof(ctx context.Context, tx *sql.Tx, request equipment.CPELinkCorrection) equipment.Code {
	next := request.Next
	var address, mac string
	const proof = `SELECT d.address,COALESCE(json_extract(r.body,'$.wireless_mac'),'')
 FROM devices d JOIN radio_current r ON r.device_id=d.id
 JOIN credentials c ON c.id=d.credential_id WHERE d.id=? AND d.revision=? AND r.reading_id=?
 AND json_extract(r.body,'$.revision')=d.revision AND json_extract(r.body,'$.credential_revision')=c.revision`
	if err := tx.QueryRowContext(ctx, proof, next.CPE, request.Revision, request.ReadingID).Scan(&address, &mac); err != nil {
		return equipment.Revision
	}
	sessions, code := queryEnlaceSessions(ctx, tx)
	if code != equipment.OK {
		return code
	}
	match, ok := equipment.ProvenCPELogin(address, mac, sessions)
	if request.ManualOperation != "" {
		match, ok = equipment.LoginByCaller(mac, sessions)
	}
	if !ok || !matchesCPECorrectionSource(request, match, mac) {
		return equipment.ObservationIncompatible
	}
	return equipment.OK
}

func matchesCPECorrectionSource(request equipment.CPELinkCorrection, match equipment.EnlaceSession, mac string) bool {
	normalized, valid := equipment.RadioMAC(mac)
	return valid && request.Next.MAC == normalized && match.Row.Login == request.Next.Login &&
		match.Concentrator == request.Next.Concentrator && match.Observation == request.Source.ObservationID &&
		match.Row.ID == request.Source.RowID
}

func validateCPECorrectionOwnership(ctx context.Context, tx *sql.Tx, request equipment.CPELinkCorrection) equipment.Code {
	old, next := request.Previous, request.Next
	var count int
	const conflict = `SELECT count(*) FROM radio_links
 WHERE (concentrator_id=? AND scope=? AND login=?) OR
 (json_extract(body,'$.cpe_id')=? AND NOT (concentrator_id=? AND scope=? AND login=?))`
	if err := tx.QueryRowContext(ctx, conflict, next.Concentrator, next.Scope, next.Login,
		next.CPE, old.Concentrator, old.Scope, old.Login).Scan(&count); err != nil {
		return equipment.Unavailable
	}
	if count != 0 {
		return equipment.Revision
	}
	if request.ManualOperation == "" {
		next.Origin = "enlace"
	}
	return enforceCPELinkBlock(ctx, tx, next)
}
