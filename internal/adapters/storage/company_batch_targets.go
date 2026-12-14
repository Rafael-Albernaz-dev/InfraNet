package storage

import (
	"context"
	"encoding/json"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type collectionTargetState struct {
	monitoringTargetState
	readFailing bool
}

// A group of successful readings for distinct active devices cannot change
// another request's target or open a read-failure event for it.
func (tx *companyWriteTx) preloadTargets(ctx context.Context, requests []companyWrite) {
	if len(requests) < 2 {
		return
	}
	ids := make([]string, 0, len(requests))
	seen := make(map[string]bool, len(requests))
	for _, request := range requests {
		id := request.readDeviceID
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	payload, err := json.Marshal(ids)
	if err != nil {
		return
	}
	tx.targets = tx.readTargets(ctx, string(payload), len(ids))
}

func (tx *companyWriteTx) readTargets(ctx context.Context, ids string, count int) map[string]collectionTargetState {
	const query = `SELECT d.id,d.active,d.revision,d.transport,d.address,d.port,d.fingerprint,
 COALESCE(d.credential_id,''),c.revision,EXISTS(SELECT 1 FROM vault_key WHERE singleton=1),
 EXISTS(SELECT 1 FROM device_pulse_events p WHERE p.device_id=d.id AND p.kind='` + pulse.EventReadFailing + `' AND p.ended_at='')
 FROM json_each(?) j CROSS JOIN devices d ON d.id=j.value
 LEFT JOIN credentials c ON c.id=d.credential_id
 WHERE d.active=1 AND d.trashed_at='' AND d.purged_at=''`
	rows, err := tx.QueryContext(ctx, query, ids)
	if err != nil {
		return nil
	}
	defer rows.Close()
	targets := make(map[string]collectionTargetState, count)
	for rows.Next() {
		var id string
		var target collectionTargetState
		d := &target.device
		if err := rows.Scan(&id, &d.Active, &d.Revision, &d.Transport, &d.Address, &d.Port, &d.Fingerprint,
			&d.CredentialID, &target.credential, &target.hasVault, &target.readFailing); err != nil {
			return nil
		}
		targets[id] = target
	}
	if rows.Err() != nil {
		return nil
	}
	return targets
}

func (tx *companyWriteTx) verifyTarget(ctx context.Context, target equipment.PPTarget) equipment.Code {
	device, revision := target.Device, target.Credential.Metadata.Revision
	if loaded, ok := tx.targets[device.ID]; ok {
		return loaded.verify(device, revision)
	}
	return verifyMonitoringSaveTarget(ctx, tx, device, revision)
}
