package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) SetPulsePolicy(
	ctx context.Context, company string, target equipment.PulsePolicyTarget, p equipment.PulsePolicy,
) equipment.Code {
	return s.UpdateEquipment(ctx, company, func(st *equipment.State) equipment.Code {
		return st.SetPulsePolicy(target, p, st.PulsePolicyAt(target).Revision)
	})
}

func (s *Store) EffectivePulsePolicy(ctx context.Context, company, deviceID string) (equipment.PulsePolicy, equipment.Code) {
	st, code := s.ReadEquipment(ctx, company)
	if code != equipment.OK {
		return equipment.PulsePolicy{}, code
	}
	for _, d := range st.Devices {
		if d.ID == deviceID {
			return st.ResolvePulsePolicy(d.ID, d.GroupID).Effective, equipment.OK
		}
	}
	return equipment.PulsePolicy{}, equipment.Invalid
}

func loadPulsePolicies(ctx context.Context, q queryer, st *equipment.State) error {
	rows, err := q.QueryContext(ctx, `SELECT device_id,group_id,revision,ping_seconds,losses_to_offline,read_seconds,
altered_at,altered_by FROM pulse_policies`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var deviceID, groupID sql.NullString
		var p equipment.PulsePolicyRecord
		if err := rows.Scan(&deviceID, &groupID, &p.Revision, &p.PingSeconds,
			&p.LossesToOffline, &p.ReadSeconds, &p.AlteredAt, &p.AlteredBy); err != nil {
			return err
		}
		if deviceID.Valid {
			st.DevicePulsePolicies = collectPulsePolicy(st.DevicePulsePolicies, deviceID.String, p)
		} else if groupID.Valid {
			st.GroupPulsePolicies = collectPulsePolicy(st.GroupPulsePolicies, groupID.String, p)
		} else {
			st.CompanyPulsePolicy = p
		}
	}
	return rows.Err()
}

func collectPulsePolicy(
	records map[string]equipment.PulsePolicyRecord, id string, p equipment.PulsePolicyRecord,
) map[string]equipment.PulsePolicyRecord {
	if records == nil {
		records = make(map[string]equipment.PulsePolicyRecord)
	}
	records[id] = p
	return records
}

func persistPulsePolicies(ctx context.Context, tx *sql.Tx, old, current equipment.State) equipment.Code {
	if old.CompanyPulsePolicy != current.CompanyPulsePolicy && writePulsePolicy(ctx, tx, "", "", current.CompanyPulsePolicy) != nil {
		return equipment.Unavailable
	}
	for id, p := range current.DevicePulsePolicies {
		if old.DevicePulsePolicies[id] != p && writePulsePolicy(ctx, tx, id, "", p) != nil {
			return equipment.Unavailable
		}
	}
	for id, p := range current.GroupPulsePolicies {
		if old.GroupPulsePolicies[id] != p && writePulsePolicy(ctx, tx, "", id, p) != nil {
			return equipment.Unavailable
		}
	}
	return equipment.OK
}

func writePulsePolicy(ctx context.Context, tx *sql.Tx, deviceID, groupID string, p equipment.PulsePolicyRecord) error {
	const stmt = `INSERT INTO pulse_policies
 (device_id,group_id,company_policy,revision,ping_seconds,losses_to_offline,read_seconds,altered_at,altered_by)
 VALUES(NULLIF(?,''),NULLIF(?,''),CASE WHEN ? THEN 1 END,?,?,?,?,?,?)
 ON CONFLICT DO UPDATE SET revision=excluded.revision,ping_seconds=excluded.ping_seconds,
 losses_to_offline=excluded.losses_to_offline,read_seconds=excluded.read_seconds,
 altered_at=excluded.altered_at,altered_by=excluded.altered_by`
	// ignored: SQL execution status is sufficient for this upsert.
	_, err := tx.ExecContext(ctx, stmt, deviceID, groupID, deviceID == "" && groupID == "",
		p.Revision, p.PingSeconds, p.LossesToOffline, p.ReadSeconds, p.AlteredAt, p.AlteredBy)
	return err
}
