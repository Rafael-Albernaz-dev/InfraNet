package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/equipment"
)

func loadGroupedEventDetails(ctx context.Context, tx *sql.Tx, row *equipment.EventRow) error {
	switch row.Kind {
	case "OFFLINE", "AP_CLIENTS_LOST", "SECTOR_EMPTY", "BURST":
	default:
		return nil
	}
	const query = `SELECT c.sort_at,c.source,c.legacy_kind,c.subject,
		COALESCE(NULLIF(d.identity,''),NULLIF(d.name,''),c.device_id)
		FROM event_records c LEFT JOIN devices d ON d.id=c.device_id WHERE c.parent_id=?
		ORDER BY c.sort_at,c.event_id LIMIT 30`
	const clientCount = `SELECT COUNT(*) FROM (SELECT DISTINCT device_id,subject FROM event_records
		WHERE parent_id=? AND legacy_kind='PPP_SESSION')`
	var count int
	if err := tx.QueryRowContext(ctx, clientCount, row.ID).Scan(&count); err != nil {
		return err
	}
	if count > 0 && (row.Clients == nil || *row.Clients <= count) {
		row.Clients, row.ClientsBasis = &count, "confirmed"
	}
	return detectorRows(ctx, tx, query, []any{row.ID}, func(rows *sql.Rows) error {
		var proof equipment.EventEvidence
		var kind, subject, name string
		if err := rows.Scan(&proof.At, &proof.Source, &kind, &subject, &name); err != nil {
			return err
		}
		if kind == "PPP_SESSION" {
			proof.Summary = "Queda PPPoE de " + subject + " · " + name
		} else {
			proof.Summary = "Equipamento fora: " + name
		}
		row.Evidence = append(row.Evidence, proof)
		return nil
	})
}
