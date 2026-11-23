package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/equipment"
)

func recordCPEAuthRefusal(ctx context.Context, tx *sql.Tx, d equipment.Device) error {
	a := d.LastAttempt
	if d.Role != equipment.RoleCPE || d.CredentialID == "" || a == nil ||
		a.Code != equipment.RadioCodeRemoteAuthFailed || a.CredentialRevision == 0 || a.At == "" {
		return nil
	}
	const claim = "INSERT OR IGNORE INTO cpe_auth_refusals(device_id,credential_id,credential_revision) VALUES(?,?,?)"
	result, err := tx.ExecContext(ctx, claim, d.ID, d.CredentialID, a.CredentialRevision)
	if err != nil {
		return err
	}
	added, err := result.RowsAffected()
	if err != nil || added == 0 {
		return err
	}
	const event = "INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,source) VALUES(?,?,?,?,?)"
	// ignored: event publication is committed atomically with the durable claim.
	_, err = tx.ExecContext(ctx, event, d.ID, equipment.EventCPEAuthRefused, "Senha recusada", a.At, equipment.EventSourceCollector)
	return err
}
