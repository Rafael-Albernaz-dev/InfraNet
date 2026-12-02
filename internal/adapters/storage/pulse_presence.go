package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"slices"
	"time"
)

func (s *Store) LoadPresence(ctx context.Context, company string) (map[string]pulse.DeviceStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]pulse.DeviceStatus{}
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return out, nil
	}
	rows, err := s.unit.QueryContext(ctx, "SELECT device_id,address,last_online_at,state,since FROM device_presence")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, reply, since string
		var value pulse.DeviceStatus
		if err = rows.Scan(&id, &value.Address, &reply, &value.State, &since); err != nil {
			return nil, err
		}
		if reply != "" {
			value.LastReply, err = time.Parse(time.RFC3339Nano, reply)
			if err != nil {
				return nil, err
			}
		}
		if since != "" {
			value.Since, err = time.Parse(time.RFC3339Nano, since)
			if err != nil {
				return nil, err
			}
		}
		out[id] = value
	}
	return out, rows.Err()
}

func historyTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return equipment.PPTime(at)
}

func (s *Store) SavePresence(ctx context.Context, company string, snap pulse.Snapshot, at time.Time) error {
	var failure error
	code := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		for id, value := range snap.Devices {
			if err := savePresence(ctx, tx, id, value, at); err != nil {
				failure = err
				return equipment.Unavailable
			}
			if s.collector {
				if err := saveCollectorPing(ctx, tx, id, value); err != nil {
					failure = err
					return equipment.Unavailable
				}
			}
		}
		if err := reconcileNetworkEvents(ctx, tx, snap, at); err != nil {
			failure = err
			return equipment.Unavailable
		}
		if err := reconcileConnectivityEvents(ctx, tx, snap, at); err != nil {
			failure = err
			return equipment.Unavailable
		}
		if err := reconcileBurstEvents(ctx, tx, snap.Bursts, at); err != nil {
			failure = err
			return equipment.Unavailable
		}
		if err := pulseHistoryGC(ctx, tx, at); err != nil {
			failure = err
			return equipment.Unavailable
		}
		return equipment.OK
	})
	if failure != nil {
		return failure
	}
	if code != equipment.OK {
		return errPresenceUnavailable
	}
	return nil
}

func verifiedNetworkReason(reason string) bool {
	return reason == pulse.ReasonVPNDown || reason == pulse.ReasonLocalOffline || reason == pulse.ReasonGatewaySilent
}

func shouldUpdateNetworkReason(current, next string) bool {
	if next == "" || next == current {
		return false
	}
	if verifiedNetworkReason(current) && !verifiedNetworkReason(next) {
		return false
	}
	return true
}

func reconcileNetworkEvents(ctx context.Context, tx *sql.Tx, snap pulse.Snapshot, at time.Time) error {
	active := pulse.NetworkEventKind(snap.Network)
	nowStr := equipment.PPTime(at)
	// ignored: Only the SQL error is needed; no result value is consumed.
	if _, err := tx.ExecContext(ctx,
		"UPDATE network_events SET ended_at=? WHERE kind IN (?,?) AND ended_at='' AND kind<>?",
		nowStr, pulse.EventNoNetwork, pulse.EventNoEdgeAccess, active); err != nil {
		return err
	}
	if active == "" {
		return nil
	}
	var id int64
	var currentReason string
	err := tx.QueryRowContext(ctx, "SELECT id,reason FROM network_events WHERE kind=? AND ended_at='' LIMIT 1", active).
		Scan(&id, &currentReason)
	if err == nil {
		if shouldUpdateNetworkReason(currentReason, snap.Reason) {
			// ignored: Only the SQL error is needed; no result value is consumed.
			_, err = tx.ExecContext(ctx, "UPDATE network_events SET reason=? WHERE id=?", snap.Reason, id)
			return err
		}
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	start := at
	if !snap.NetworkSince.IsZero() && !snap.NetworkSince.After(at) {
		start = snap.NetworkSince
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx,
		"INSERT INTO network_events(kind,started_at,ended_at,devices,members_json,reason) VALUES(?,?,'',0,'[]',?)",
		active, equipment.PPTime(start), snap.Reason)
	return err
}

func openBurstEvents(ctx context.Context, tx *sql.Tx) (map[string]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,started_at FROM network_events WHERE kind=? AND ended_at=''", pulse.EventBurst)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id int64
		var started string
		if err = rows.Scan(&id, &started); err != nil {
			return nil, err
		}
		out[started] = id
	}
	return out, rows.Err()
}

func upsertBurstEvent(ctx context.Context, tx *sql.Tx, open map[string]int64, b pulse.Burst, at time.Time) (int64, error) {
	start := b.Start
	if start.IsZero() {
		start = at
	}
	startStr := equipment.PPTime(start)
	members := slices.Clone(b.Members)
	slices.Sort(members)
	body, err := json.Marshal(members)
	if err != nil {
		return 0, err
	}
	if id, ok := open[startStr]; ok {
		// ignored: Only the SQL error is needed; no result value is consumed.
		_, err = tx.ExecContext(ctx, "UPDATE network_events SET devices=?,members_json=? WHERE id=?", len(members), string(body), id)
		return id, err
	}
	res, err := tx.ExecContext(ctx,
		"INSERT INTO network_events(kind,started_at,ended_at,devices,members_json) VALUES(?,?,'',?,?)",
		pulse.EventBurst, startStr, len(members), string(body))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err == nil {
		open[startStr] = id
	}
	return id, err
}

func reconcileBurstEvents(ctx context.Context, tx *sql.Tx, bursts []pulse.Burst, at time.Time) error {
	open, err := openBurstEvents(ctx, tx)
	if err != nil {
		return err
	}
	active := map[int64]bool{}
	for _, b := range bursts {
		id, err := upsertBurstEvent(ctx, tx, open, b, at)
		if err != nil {
			return err
		}
		active[id] = true
		for _, member := range b.Members {
			// ignored: Only the SQL error is needed; no result value is consumed.
			if _, err = tx.ExecContext(ctx,
				"UPDATE device_pulse_events SET burst_id=? WHERE device_id=? AND kind='OFFLINE' AND ended_at='' AND burst_id IS NULL",
				id, member); err != nil {
				return err
			}
		}
	}
	nowStr := equipment.PPTime(at)
	for _, id := range open {
		if active[id] {
			continue
		}
		// ignored: Only the SQL error is needed; no result value is consumed.
		if _, err = tx.ExecContext(ctx, "UPDATE network_events SET ended_at=? WHERE id=?", nowStr, id); err != nil {
			return err
		}
	}
	return nil
}

var errPresenceUnavailable = &presenceError{}

type presenceError struct{}

func (*presenceError) Error() string { return "presence persistence unavailable" }
func savePresence(ctx context.Context, tx *sql.Tx, id string, value pulse.DeviceStatus, at time.Time) error {
	var address, reply, since string
	var state pulse.State
	var saved int64
	err := tx.QueryRowContext(ctx, "SELECT address,last_online_at,state,since,saved_at FROM device_presence WHERE device_id=?", id).
		Scan(&address, &reply, &state, &since, &saved)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	previous := pulse.DeviceStatus{Address: address, State: state}
	changed := pulse.PresenceChanged(previous, value)
	if !pulse.PresenceDue(previous, value, time.Unix(saved, 0), at) {
		return nil
	}
	if changed {
		start := historyTime(value.Since)
		// ignored: Only the SQL error is consumed; the result carries no required domain value.
		// ignored: Only the SQL error is needed; no result value is consumed.
		if _, err = tx.ExecContext(ctx, "UPDATE device_pulse_events SET ended_at=? WHERE device_id=? AND kind IN ('ONLINE"+
			"','OFFLINE') AND ended_at=''", start, id); err != nil {
			return err
		}
		inMaint := 0
		if value.State == pulse.Offline && (value.InMaintenance || deviceInMaintenanceSQL(ctx, tx, id, start)) {
			inMaint = 1
		}
		// ignored: Only the SQL error is needed; no result value is consumed.
		if _, err = tx.ExecContext(ctx,
			"INSERT INTO device_pulse_events(device_id,kind,started_at,in_maintenance) VALUES(?,?,?,?)",
			id,
			value.State,
			start,
			inMaint); err != nil {
			return err
		}
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx, `INSERT INTO device_presence VALUES(?,?,?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET
 address=excluded.address,last_online_at=excluded.last_online_at,state=excluded.state,since=excluded.since,saved_at=excluded.saved_at`,
		id, value.Address, historyTime(value.LastReply), value.State, historyTime(value.Since), at.Unix())
	return err
}

func bumpSessionHistory(ctx context.Context, tx *sql.Tx) error {
	// ignored: Only the statement error is relevant for this counter.
	_, err := tx.ExecContext(ctx, "UPDATE session_history_generation SET generation=generation+1 WHERE singleton=1")
	return err
}
func pulseHistoryGC(ctx context.Context, tx *sql.Tx, at time.Time) error {
	cut := equipment.PPTime(at.Add(-pulse.HistoryRetention))
	result, err := tx.ExecContext(ctx, "DELETE FROM session_history WHERE disconnected_at<>'' AND disconnected_at<?", cut)
	if err != nil {
		return err
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if removed > 0 {
		if err = bumpSessionHistory(ctx, tx); err != nil {
			return err
		}
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM device_pulse_events WHERE started_at<? AND ended_at<>''", cut); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM network_events WHERE started_at<? AND ended_at<>''", cut); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM collector_connectivity_events WHERE started_at<? AND ended_at<>''", cut); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM ppp_secret_removals WHERE removed_at IS NOT NULL AND removed_at<?", cut); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM ppp_log_reasons WHERE at<?", equipment.PPTime(at.Add(-logReasonRetention))); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM device_events WHERE at<?", cut); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM ap_client_samples WHERE at<?", equipment.PPTime(at.Add(-apSampleRetention))); err != nil {
		return err
	}
	logCut := equipment.PPTime(at.Add(-deviceLogRetention))
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM device_log_lines WHERE last_at<?", logCut); err != nil {
		return err
	}
	// ignored: Only the statement error is relevant to retention.
	if _, err = tx.ExecContext(ctx, "DELETE FROM device_equipment_events WHERE at<?", at.Add(-pulse.HistoryRetention).Unix()); err != nil {
		return err
	}
	if err = pruneCollectorHealthHistory(ctx, tx, at); err != nil {
		return err
	}
	return purgeExpiredTrashSQL(ctx, tx, at)
}

func pruneCollectorHealthHistory(ctx context.Context, tx *sql.Tx, at time.Time) error {
	cutUnix := at.Add(-collectorSampleRetention).Unix()
	// ignored: only the SQL error is relevant to retention.
	if _, err := tx.ExecContext(ctx, "DELETE FROM collector_read_attempts WHERE at_unix < ?", cutUnix); err != nil {
		return err
	}
	const pruneBuckets = "DELETE FROM collector_sample_buckets WHERE kind IN ('ping','metric') AND bucket < ?"
	// ignored: only the SQL error is relevant to retention.
	if _, err := tx.ExecContext(ctx, pruneBuckets, (cutUnix/900)*900); err != nil {
		return err
	}
	hourCut := (cutUnix / 3600) * 3600
	// ignored: only the SQL error is relevant to retention.
	if _, err := tx.ExecContext(ctx, "DELETE FROM collector_read_attempt_hourly WHERE hour_bucket < ?", hourCut); err != nil {
		return err
	}
	// ignored: only the SQL error is relevant to retention.
	_, err := tx.ExecContext(ctx, "DELETE FROM collector_read_fault_hourly WHERE hour_bucket < ?", hourCut)
	return err
}

func deviceInMaintenanceSQL(ctx context.Context, tx *sql.Tx, id, at string) bool {
	var until string
	if err := tx.QueryRowContext(ctx, "SELECT maintenance_until FROM devices WHERE id=?", id).Scan(&until); err != nil {
		return false
	}
	if until == "" {
		return false
	}
	deadline, err := time.Parse(time.RFC3339Nano, until)
	if err != nil {
		return false
	}
	now, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return false
	}
	return now.Before(deadline)
}

func purgeExpiredTrashSQL(ctx context.Context, tx *sql.Tx, at time.Time) error {
	cut := equipment.PPTime(at.Add(-30 * 24 * time.Hour))
	rows, err := tx.QueryContext(ctx, "SELECT id FROM devices WHERE purged_at='' AND trashed_at<>'' AND trashed_at<=?", cut)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	now := equipment.PPTime(at)
	for _, id := range ids {
		if err = markDevicePurged(ctx, tx, id, now); err != nil {
			return err
		}
	}
	return nil
}
