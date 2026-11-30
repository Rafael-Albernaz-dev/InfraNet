package storage

import (
	"context"
	"database/sql"
	"errors"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) APMapDivergence(ctx context.Context, company, ap string) (*equipment.APMapDivergence, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	return queryAPMapDivergence(ctx, s.unit, ap)
}

func queryAPMapDivergence(ctx context.Context, db queryer, ap string) (*equipment.APMapDivergence, equipment.Code) {
	const query = `SELECT a.ap_id,a.concentrator_id,a.from_interface,a.to_interface,a.revision,a.matching,a.total,a.proof_at
	  FROM ap_map_divergences a JOIN ap_map_revision r ON a.revision=r.revision WHERE a.ap_id=?`
	var item equipment.APMapDivergence
	err := db.QueryRowContext(ctx, query, ap).Scan(
		&item.AP, &item.Concentrator, &item.From, &item.To, &item.Revision, &item.Matching, &item.Total, &item.ProofAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, equipment.OK
	}
	if err != nil {
		return nil, equipment.Unavailable
	}
	return &item, equipment.OK
}

func (s *Store) SaveAPMapDivergences(ctx context.Context, company string, revision uint64,
	items map[string]equipment.APMapDivergence,
) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		current, code := queryAPMapRevision(ctx, tx)
		if code != equipment.OK {
			return code
		}
		if current != revision {
			return equipment.Revision
		}
		if code = removeResolvedAPMaps(ctx, tx, items); code != equipment.OK {
			return code
		}
		for _, item := range items {
			if code = saveAPMapDivergence(ctx, tx, item); code != equipment.OK {
				return code
			}
		}
		return equipment.OK
	})
}

func removeResolvedAPMaps(ctx context.Context, tx *sql.Tx, items map[string]equipment.APMapDivergence) equipment.Code {
	rows, err := tx.QueryContext(ctx, "SELECT ap_id FROM ap_map_divergences")
	if err != nil {
		return equipment.Unavailable
	}
	defer rows.Close()
	var resolved []string
	for rows.Next() {
		var ap string
		if rows.Scan(&ap) != nil {
			return equipment.Unavailable
		}
		// ignored: only whether the warning is still present matters.
		if _, remains := items[ap]; !remains {
			resolved = append(resolved, ap)
		}
	}
	if rows.Err() != nil {
		return equipment.Unavailable
	}
	for _, ap := range resolved {
		// ignored: no row count is needed when retiring a resolved warning.
		if _, err := tx.ExecContext(ctx, "DELETE FROM ap_map_divergences WHERE ap_id=?", ap); err != nil {
			return equipment.Unavailable
		}
	}
	return equipment.OK
}

func saveAPMapDivergence(ctx context.Context, tx *sql.Tx, item equipment.APMapDivergence) equipment.Code {
	const upsert = `INSERT INTO ap_map_divergences VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(ap_id) DO UPDATE SET
	  concentrator_id=excluded.concentrator_id, from_interface=excluded.from_interface, to_interface=excluded.to_interface,
	  revision=excluded.revision, matching=excluded.matching, total=excluded.total, proof_at=excluded.proof_at
	  WHERE concentrator_id<>excluded.concentrator_id OR from_interface<>excluded.from_interface OR to_interface<>excluded.to_interface
	    OR revision<>excluded.revision OR matching<>excluded.matching OR total<>excluded.total OR proof_at<>excluded.proof_at`
	// ignored: inserting or keeping an identical warning are both successful.
	if _, err := tx.ExecContext(ctx, upsert, item.AP, item.Concentrator, item.From, item.To, item.Revision,
		item.Matching, item.Total, item.ProofAt); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}
