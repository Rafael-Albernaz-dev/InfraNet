package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) InterfaceAPRevision(ctx context.Context, company string) (uint64, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return 0, equipment.Changed
	}
	if s.checkActive() != nil {
		return 0, equipment.Unavailable
	}
	return queryAPMapRevision(ctx, s.unit)
}

func queryAPMapRevision(ctx context.Context, db queryer) (uint64, equipment.Code) {
	var revision uint64
	if db.QueryRowContext(ctx, "SELECT revision FROM ap_map_revision WHERE singleton=1").Scan(&revision) != nil {
		return 0, equipment.Unavailable
	}
	return revision, equipment.OK
}

func (s *Store) CorrectInterfaceAP(ctx context.Context, company string, move equipment.InterfaceAPMove) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		stamp := fmt.Sprintf("ap-map:%q:%q:%q:%q:%d", move.Concentrator, move.AP, move.From, move.To, move.Revision)
		// ignored: a matching receipt returns the previous result.
		_, known, code := ppReceipt(ctx, tx, move.Operation, stamp)
		if known || code != equipment.OK {
			return code
		}
		revision, code := queryAPMapRevision(ctx, tx)
		if code != equipment.OK {
			return code
		}
		if revision != move.Revision {
			return equipment.Revision
		}
		observed, code := queryAPMapDivergence(ctx, tx, move.AP)
		request := move
		request.Operation = ""
		if code != equipment.OK {
			return code
		}
		if observed == nil || observed.InterfaceAPMove != request || !equipment.APRegistrationTimeFresh(observed.ProofAt, time.Now()) {
			return equipment.Revision
		}
		if code = moveInterfaceAP(ctx, tx, move); code != equipment.OK {
			return code
		}
		const receipt = "INSERT INTO equipment_operations VALUES(?,?,?)"
		// ignored: the transaction only needs the insert error.
		if _, err := tx.ExecContext(ctx, receipt, move.Operation, stamp, move.AP); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}

func moveInterfaceAP(ctx context.Context, tx *sql.Tx, move equipment.InterfaceAPMove) equipment.Code {
	const update = `UPDATE ppp_interface_aps SET interface=? WHERE concentrator_id=? AND interface=? AND ap_id=?
	  AND EXISTS (SELECT 1 FROM devices a WHERE a.id=? AND a.active=1 AND a.role='ap')
	  AND EXISTS (SELECT 1 FROM devices d WHERE d.id=? AND d.active=1 AND d.role='concentrator')
	  AND EXISTS (SELECT 1 FROM ppp_catalog c,json_each(c.body) e WHERE c.device_id=?
	    AND json_extract(e.value,'$.kind')='server' AND json_extract(e.value,'$.interface')=?
	    AND COALESCE(json_extract(e.value,'$.invalid'),0)=0)`
	result, err := tx.ExecContext(ctx, update, move.To, move.Concentrator, move.From, move.AP,
		move.AP, move.Concentrator, move.Concentrator, move.To)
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
