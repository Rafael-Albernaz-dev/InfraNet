package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func recordPulseReadSuccess(ctx context.Context, tx collectionQueries, target equipment.PPTarget, reading pulse.Reading) error {
	at := reading.At
	if at.IsZero() {
		at = time.Now().UTC()
	}
	durMS := int64(0)
	if !reading.Started.IsZero() && at.After(reading.Started) {
		durMS = at.Sub(reading.Started).Milliseconds()
	}
	// ignored: only the SQL error is relevant for read attempt telemetry.
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO collector_read_attempts(device_id,at_unix,success,fault,duration_ms,credential_rev) VALUES(?,?,1,'',?,?)",
		target.Device.ID, at.Unix(), durMS, target.Credential.Metadata.Revision); err != nil {
		return err
	}
	stamp := equipment.PPTime(at)
	const upsertState = `INSERT INTO collector_read_state(device_id,consecutive_failures,last_success_at,refused_cred_rev,refused_fault)
 VALUES(?,0,?,0,'') ON CONFLICT(device_id) DO UPDATE SET
 consecutive_failures=0,last_success_at=excluded.last_success_at,refused_cred_rev=0,refused_fault=''`
	// ignored: only the SQL error is relevant for read state upsert.
	if _, err := tx.ExecContext(ctx, upsertState, target.Device.ID, stamp); err != nil {
		return err
	}
	if batch, ok := tx.(*companyWriteTx); ok {
		if loaded, known := batch.targets[target.Device.ID]; known && !loaded.readFailing {
			return nil
		}
	}
	return closeReadFailingOnSuccess(ctx, tx, target.Device.ID, stamp)
}

func closeReadFailingOnSuccess(ctx context.Context, tx collectionQueries, deviceID, stamp string) error {
	const open = "device_id=? AND kind='" + pulse.EventReadFailing + "' AND ended_at=''"
	var exists bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM device_pulse_events WHERE "+open+")", deviceID).Scan(&exists)
	if err != nil || !exists {
		return err
	}
	// ignored: only the SQL error is relevant when closing an open READ_FAILING event.
	_, err = tx.ExecContext(ctx, "UPDATE device_pulse_events SET ended_at=? WHERE "+open, stamp, deviceID)
	return err
}

func (s *Store) RecordPulseReadFailure(
	ctx context.Context,
	company string,
	target equipment.PPTarget,
	attempt pulse.ReadAttempt,
	deviceState pulse.State,
	network pulse.Network,
) equipment.Code {
	if pulse.ShouldIgnoreReadFailure(deviceState, network) {
		return equipment.OK
	}
	request := companyWrite{run: func(ctx context.Context, unit *Store, tx *companyWriteTx) companyWriteResult {
		if err := recordPulseReadFailureTx(ctx, tx.Tx, unit.collector, target, attempt); err != nil {
			return companyWriteResult{code: equipment.Unavailable, err: err}
		}
		return companyWriteResult{code: equipment.OK}
	}}
	return s.submitCompanyWrite(ctx, company, request).code
}

func recordPulseReadFailureTx(
	ctx context.Context,
	tx *sql.Tx,
	isCollector bool,
	target equipment.PPTarget,
	attempt pulse.ReadAttempt,
) error {
	at := attempt.At
	if at.IsZero() {
		at = time.Now().UTC()
	}
	stamp := equipment.PPTime(at)
	fault := string(attempt.Fault)
	if pulse.IsAuthRefused(attempt.Fault) {
		const upsertRefused = `INSERT INTO collector_read_state(device_id,last_fault,last_fault_at,refused_cred_rev,refused_fault)
 VALUES(?,?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET
 last_fault=excluded.last_fault,last_fault_at=excluded.last_fault_at,
 refused_cred_rev=excluded.refused_cred_rev,refused_fault=excluded.refused_fault`
		// ignored: only the SQL error is relevant for auth refusal state.
		_, err := tx.ExecContext(ctx, upsertRefused, target.Device.ID, fault, stamp, attempt.CredentialRevision, fault)
		return err
	}
	// ignored: only the SQL error is relevant for failed read attempt telemetry.
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO collector_read_attempts(device_id,at_unix,success,fault,duration_ms,credential_rev) VALUES(?,?,0,?,?,?)",
		target.Device.ID, at.Unix(), fault, max(int64(0), attempt.DurationMS), attempt.CredentialRevision); err != nil {
		return err
	}
	if isCollector {
		if err := saveCollectorSample(ctx, tx, collectorSample{"metric", target.Device.ID, at, 60, false}); err != nil {
			return err
		}
	}
	consecutive, err := bumpReadFailureState(ctx, tx, target.Device.ID, fault, stamp)
	if err != nil {
		return err
	}
	windowCount, commonFault, err := recentReadFailureStats(ctx, tx, target.Device.ID, at.Add(-pulse.ReadFailWindow).Unix())
	if err != nil {
		return err
	}
	if commonFault == "" {
		commonFault = fault
	}
	if pulse.EvaluateReadFailing(consecutive, windowCount) {
		return upsertReadFailingEvent(ctx, tx, target.Device.ID, stamp, max(consecutive, windowCount), commonFault)
	}
	return nil
}

func bumpReadFailureState(ctx context.Context, tx *sql.Tx, deviceID, fault, stamp string) (int, error) {
	const upsert = `INSERT INTO collector_read_state(device_id,consecutive_failures,last_fault,last_fault_at)
 VALUES(?,1,?,?) ON CONFLICT(device_id) DO UPDATE SET
 consecutive_failures=consecutive_failures+1,last_fault=excluded.last_fault,last_fault_at=excluded.last_fault_at`
	// ignored: only the SQL error is relevant for failure counter update.
	if _, err := tx.ExecContext(ctx, upsert, deviceID, fault, stamp); err != nil {
		return 0, err
	}
	var consecutive int
	err := tx.QueryRowContext(ctx, "SELECT consecutive_failures FROM collector_read_state WHERE device_id=?", deviceID).Scan(&consecutive)
	return consecutive, err
}

func recentReadFailureStats(ctx context.Context, tx *sql.Tx, deviceID string, sinceUnix int64) (int, string, error) {
	var total int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM collector_read_attempts WHERE device_id=? AND success=0 AND at_unix>=?",
		deviceID, sinceUnix).Scan(&total); err != nil {
		return 0, "", err
	}
	var common string
	err := tx.QueryRowContext(ctx, `SELECT fault FROM collector_read_attempts
 WHERE device_id=? AND success=0 AND at_unix>=? AND fault<>''
 GROUP BY fault ORDER BY COUNT(*) DESC, MAX(at_unix) DESC LIMIT 1`,
		deviceID, sinceUnix).Scan(&common)
	if err == sql.ErrNoRows {
		return total, "", nil
	}
	return total, common, err
}

func upsertReadFailingEvent(ctx context.Context, tx *sql.Tx, deviceID, stamp string, count int, commonFault string) error {
	var id int64
	err := tx.QueryRowContext(ctx,
		"SELECT id FROM device_pulse_events WHERE device_id=? AND kind=? AND ended_at='' LIMIT 1",
		deviceID, pulse.EventReadFailing).Scan(&id)
	if err == nil {
		// ignored: only the SQL error is relevant when updating the open READ_FAILING event.
		_, err = tx.ExecContext(ctx,
			"UPDATE device_pulse_events SET count=?, after_value=?, before_value='12h' WHERE id=?",
			count, commonFault, id)
		return err
	}
	if err != sql.ErrNoRows {
		return err
	}
	// ignored: only the SQL error is relevant when opening a READ_FAILING event.
	_, err = tx.ExecContext(ctx,
		"INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at,before_value,after_value,count) VALUES(?,?,?,'','12h',?,?)",
		deviceID, pulse.EventReadFailing, stamp, commonFault, count)
	return err
}

func (s *Store) IsReadCredentialRefused(ctx context.Context, company, deviceID string, credRev uint64) bool {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return false
	}
	var refusedRev uint64
	var fault string
	err := unit.unit.QueryRowContext(ctx,
		"SELECT refused_cred_rev, refused_fault FROM collector_read_state WHERE device_id=?",
		deviceID).Scan(&refusedRev, &fault)
	return err == nil && fault != "" && refusedRev == credRev
}
