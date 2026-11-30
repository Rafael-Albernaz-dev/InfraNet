package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) CPELinkBlocks(ctx context.Context, company string) ([]equipment.LinkBlock, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	rows, err := s.unit.QueryContext(ctx, "SELECT concentrator_id,login,cpe_id FROM cpe_link_blocks")
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	var blocks []equipment.LinkBlock
	for rows.Next() {
		var block equipment.LinkBlock
		if rows.Scan(&block.Concentrator, &block.Login, &block.CPE) != nil {
			return nil, equipment.Unavailable
		}
		blocks = append(blocks, block)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return blocks, equipment.OK
}

func enforceCPELinkBlock(ctx context.Context, tx *sql.Tx, link equipment.RadioLink) equipment.Code {
	const pair = " WHERE concentrator_id=? AND login=? AND cpe_id=?"
	if link.Origin == "enlace" {
		var count int
		if tx.QueryRowContext(ctx, "SELECT count(*) FROM cpe_link_blocks"+pair,
			link.Concentrator, link.Login, link.CPE).Scan(&count) != nil {
			return equipment.Unavailable
		}
		if count != 0 {
			return equipment.RadioCodeLinkUnconfirmed
		}
		return equipment.OK
	}
	// ignored: an absent block is valid on a first manual link.
	if _, err := tx.ExecContext(ctx, "DELETE FROM cpe_link_blocks"+pair, link.Concentrator, storedRadioLinkKey(link), link.CPE); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}
