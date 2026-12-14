package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"infradesktop/internal/modules/equipment"
	"slices"
	"strings"
	"time"
)

func (s *Store) FinishPPCollection(
	ctx context.Context, company string, target equipment.PPTarget,
	job string, a equipment.PPAttempt, o *equipment.PPObservation,
) equipment.Code {
	staged := clonePPPublication(o)
	result := s.ppWritePPPoE(ctx, company, staged != nil, func(unit *Store, tx *sql.Tx) equipment.Code {
		s.observe("pp-phase-read-start")
		t, code := s.verifyCollectionTarget(ctx, tx, company, target, job)
		if code != equipment.OK {
			return code
		}
		if staged != nil {
			if code = unit.savePPCollection(ctx, tx, staged); code != equipment.OK {
				return code
			}
		} else {
			_, err := tx.ExecContext(
				ctx, "UPDATE device_monitoring_checkpoint SET continuous=0 WHERE device_id=?",
				t.Device.ID,
			)
			if err != nil {
				return equipment.Unavailable
			}
		}
		// ignored: The same immutable row was serialized successfully by the quota check above.
		b, _ := json.Marshal(a)
		_, e := tx.ExecContext(
			ctx,
			"UPDATE pppoe_attempts SET meta_json=? WHERE device_id=? AND scope=? AND job_id=?",
			string(b), t.Device.ID, equipment.PPScope, job,
		)
		if e != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
	if result == equipment.OK && o != nil {
		*o = *staged
	}
	return result
}

func clonePPPublication(o *equipment.PPObservation) *equipment.PPObservation {
	if o == nil {
		return nil
	}
	staged := *o
	staged.Rows = slices.Clone(o.Rows)
	return &staged
}

func (s *Store) verifyCollectionTarget(
	ctx context.Context, tx *sql.Tx, company string, target equipment.PPTarget, job string,
) (equipment.PPTarget, equipment.Code) {
	t, c := ppTarget(ctx, tx, s.installation, company, target.Device.ID, false)
	if c != equipment.OK {
		return t, c
	}
	sameConn := equipment.PPConnection(t.Device) == equipment.PPConnection(target.Device)
	sameCred := t.Credential.Metadata.Revision == target.Credential.Metadata.Revision
	if !t.Device.Active || t.Device.Revision != target.Device.Revision || !sameConn || !sameCred {
		return t, equipment.Revision
	}
	var currentJob string
	err := tx.QueryRowContext(
		ctx, "SELECT job_id FROM pppoe_attempts WHERE device_id=? AND scope=?",
		t.Device.ID, equipment.PPScope,
	).Scan(&currentJob)
	if err != nil || currentJob != job {
		return t, equipment.Revision
	}
	return t, equipment.OK
}

func (s *Store) savePPCollection(ctx context.Context, tx *sql.Tx, o *equipment.PPObservation) equipment.Code {
	saved, code := ppMeta(ctx, tx, o.DeviceID, o.ID)
	if code == equipment.OK {
		if code = loadPublishedPPRows(ctx, tx, saved); code == equipment.OK {
			*o = *saved
		}
		return code
	}
	if code != equipment.ObservationMissing {
		return code
	}
	return s.persistPPCollection(ctx, tx, o)
}

func (s *Store) persistPPCollection(ctx context.Context, tx *sql.Tx, o *equipment.PPObservation) equipment.Code {
	previous, previousID, code := loadPreviousPPObservation(ctx, tx, o.DeviceID)
	if code != equipment.OK {
		return code
	}
	if o.Wallet, code = readPPPWallet(ctx, tx, o.DeviceID); code != equipment.OK {
		return code
	}
	if code = equipment.ReconcilePP(previous, o); code != equipment.OK {
		return code
	}
	seen, err := onlineSeenOnOtherConcentrators(ctx, tx, o.DeviceID)
	if err != nil {
		return equipment.Unavailable
	}
	equipment.DropOfflineSeenElsewhere(o, seen)
	s.observe("pp-phase-serialize-start")
	if code = enforcePPObservationQuota(ctx, tx, o, previousID); code != equipment.OK {
		return code
	}
	s.observe("pp-phase-inserts-start")
	if err := checkpointEnlaceOnline(ctx, tx, o.DeviceID); err != nil {
		return equipment.Unavailable
	}
	if code = s.insertPPObservationAndRows(ctx, tx, o); code != equipment.OK {
		return code
	}
	if err := checkpointEnlaceOnline(ctx, tx, o.DeviceID); err != nil {
		return equipment.Unavailable
	}
	s.observe("pp-phase-cascade-start")
	if code = finalizePPObservationCascade(ctx, tx, previous, o); code != equipment.OK {
		return code
	}
	if err := recordSessionHistory(ctx, tx, o); err != nil {
		return equipment.Unavailable
	}
	atlasChanges, err := recordAtlasSessionChanges(ctx, tx, previous, o)
	if err != nil {
		return equipment.Unavailable
	}
	if atlasChanges > 0 {
		s.notifyAtlasWakeLocked()
	}
	if err := s.removeOfflinePeers(ctx, tx, o); err != nil {
		return equipment.Unavailable
	}
	s.observe("pp-phase-cascade-end")
	return equipment.OK
}

func loadPreviousPPObservation(
	ctx context.Context, tx *sql.Tx, deviceID string,
) (*equipment.PPObservation, string, equipment.Code) {
	var previousID string
	err := tx.QueryRowContext(
		ctx, "SELECT observation_id FROM pppoe_current WHERE device_id=? AND scope=?",
		deviceID, equipment.PPScope,
	).Scan(&previousID)
	if err == sql.ErrNoRows {
		return nil, "", equipment.OK
	}
	if err != nil {
		return nil, "", equipment.Unavailable
	}
	previous, code := ppMeta(ctx, tx, deviceID, previousID)
	if code != equipment.OK {
		return nil, "", code
	}
	if code = loadPublishedPPRows(ctx, tx, previous); code != equipment.OK {
		return nil, "", code
	}
	return previous, previousID, equipment.OK
}

func loadPublishedPPRows(ctx context.Context, tx *sql.Tx, o *equipment.PPObservation) equipment.Code {
	rows, err := tx.QueryContext(
		ctx, "SELECT row_json FROM pppoe_row_values WHERE observation_id=? ORDER BY ordinal", o.ID,
	)
	if err != nil {
		return equipment.Unavailable
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		var row equipment.PPRow
		if rows.Scan(&body) != nil || json.Unmarshal([]byte(body), &row) != nil {
			return equipment.Unavailable
		}
		o.Rows = append(o.Rows, row)
	}
	if rows.Err() != nil || len(o.Rows) != o.Count {
		return equipment.Unavailable
	}
	return equipment.OK
}

func enforcePPObservationQuota(
	ctx context.Context, tx *sql.Tx, o *equipment.PPObservation, previousID string,
) equipment.Code {
	if !ppWithinBudget(o) {
		return equipment.Limit
	}
	var existing int64
	err := tx.QueryRowContext(ctx, "SELECT "+ppBaseBytesExpression).Scan(&existing)
	if err != nil {
		return equipment.Unavailable
	}
	var reclaim int64
	if previousID != "" {
		query := "SELECT CASE WHEN EXISTS(SELECT 1 FROM pppoe_references r " +
			"WHERE r.observation_id=o.id) THEN 0 ELSE o.payload_bytes END " +
			"FROM pppoe_observations o WHERE o.id=?"
		if tx.QueryRowContext(ctx, query, previousID).Scan(&reclaim) != nil {
			return equipment.Unavailable
		}
	}
	// Most companies are far from the total quota. The monitoring cap bounds
	// this term, and the exact joint usage is checked before commit.
	if existing-reclaim+int64(o.Bytes)+monitoringBytesLimit <= equipment.PPCompanyBytes {
		return equipment.OK
	}
	existing, err = ppTotalBytes(ctx, tx)
	if err != nil {
		return equipment.Unavailable
	}
	if existing-reclaim+int64(o.Bytes) > equipment.PPCompanyBytes {
		target := equipment.PPCompanyBytes + reclaim - int64(o.Bytes)
		err = trimMonitoring(ctx, tx, target, time.Now().Unix())
		if err != nil && !errors.Is(err, errMonitoringQuota) {
			return equipment.Unavailable
		}
		existing, err = ppTotalBytes(ctx, tx)
		if err != nil {
			return equipment.Unavailable
		}
	}
	if existing-reclaim+int64(o.Bytes) > equipment.PPCompanyBytes {
		ppOmitContext(o)
		if !ppWithinBudget(o) || existing-reclaim+int64(o.Bytes) > equipment.PPCompanyBytes {
			return equipment.Limit
		}
	}
	return equipment.OK
}

func (s *Store) insertPPObservationAndRows(
	ctx context.Context, tx *sql.Tx, o *equipment.PPObservation,
) equipment.Code {
	// ignored: The same immutable row was serialized successfully by the quota check above.
	b, _ := json.Marshal(o)
	_, err := tx.ExecContext(
		ctx, "INSERT INTO pppoe_observations VALUES(?,?,?,?,?,?,?)",
		o.ID, o.DeviceID, equipment.PPScope, string(b), len(b), o.Count, o.Bytes,
	)
	if err != nil {
		return equipment.Unavailable
	}
	if code := s.insertPPRowBatches(ctx, tx, o); code != equipment.OK {
		return code
	}
	query := "INSERT INTO pppoe_current VALUES(?,?,?) " +
		"ON CONFLICT(device_id,scope) DO UPDATE SET observation_id=excluded.observation_id"
	if _, err = tx.ExecContext(ctx, query, o.DeviceID, equipment.PPScope, o.ID); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func (s *Store) insertPPRowBatches(
	ctx context.Context, tx *sql.Tx, o *equipment.PPObservation,
) equipment.Code {
	valuesFor := func(n int) string {
		return strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?,?,?,?,?),", n), ",")
	}
	full, e := tx.PrepareContext(ctx, "INSERT INTO pppoe_rows VALUES"+valuesFor(equipment.PageSize))
	if e != nil {
		return equipment.Unavailable
	}
	defer full.Close()
	for start := 0; start < len(o.Rows); start += equipment.PageSize {
		end := min(start+equipment.PageSize, len(o.Rows))
		args := buildPPRowBatchArgs(o, start, end)
		var err error
		if end-start == equipment.PageSize {
			_, err = full.ExecContext(ctx, args...)
		} else {
			_, err = tx.ExecContext(
				ctx, "INSERT INTO pppoe_rows VALUES"+valuesFor(end-start), args...,
			)
		}
		if err != nil {
			s.observe("pp-phase-inserts-error")
			return equipment.Unavailable
		}
	}
	return equipment.OK
}

func buildPPRowBatchArgs(o *equipment.PPObservation, start, end int) []any {
	args := make([]any, 0, (end-start)*10)
	for i := start; i < end; i++ {
		r := o.Rows[i]
		// ignored: The same immutable row was serialized successfully by the quota check above.
		body, _ := marshalStoredPPRow(o, r)
		var uptime any
		if r.Uptime.Known {
			uptime = r.Uptime.Min
		}
		search := strings.ToLower(r.Login + " " + r.Address + " " + r.Caller)
		args = append(
			args,
			o.ID, r.ID, i, r.Login, nullablePP(r.Address),
			nullablePP(r.Caller), search, uptime, string(body), len(body),
		)
	}
	return args
}

func finalizePPObservationCascade(
	ctx context.Context, tx *sql.Tx, previous, o *equipment.PPObservation,
) equipment.Code {
	if ppGC(ctx, tx) != nil {
		return equipment.Unavailable
	}
	if err := recordSessionMonitoring(ctx, tx, previous, o); err != nil {
		return equipment.Unavailable
	}
	if err := trimMonitoring(ctx, tx, equipment.PPCompanyBytes, time.Now().Unix()); err != nil {
		if errors.Is(err, errMonitoringQuota) {
			return equipment.Limit
		}
		return equipment.Unavailable
	}
	return equipment.OK
}

func ppWithinBudget(o *equipment.PPObservation) bool {
	if o == nil || len(o.Rows) > equipment.PPMaxRows ||
		o.Quality.Status != "complete" || !o.Quality.Terminated || !o.Quality.MembershipChecked {
		return false
	}
	rowsBytes, oversized, ok := measurePPRowBytes(o)
	if !ok {
		return false
	}
	if oversized {
		if !ppOmitContext(o) {
			return false
		}
		return ppWithinBudget(o)
	}
	return solvePPObservationSize(o, rowsBytes)
}
func measurePPRowBytes(o *equipment.PPObservation) (int, bool, bool) {
	rowsBytes := 0
	oversized := false
	seen := map[string]bool{}
	for _, r := range o.Rows {
		logical, e := json.Marshal(r)
		if e != nil {
			return 0, false, false
		}
		b, e := marshalStoredPPRow(o, r)
		if e != nil || seen[r.ID] || r.ID == "" {
			return 0, false, false
		}
		oversized = oversized || len(logical) > equipment.PPRowBytes
		seen[r.ID] = true
		rowsBytes += len(b)
	}
	return rowsBytes, oversized, true
}

func solvePPObservationSize(o *equipment.PPObservation, rowsBytes int) bool {
	o.Count = len(o.Rows)
	originalRows := len(o.Rows)
	for removed := 0; removed <= originalRows; removed++ {
		if !stabilizePPMetadataBytes(o, rowsBytes) {
			return false
		}
		if o.Bytes <= equipment.PPObservationBytes {
			return true
		}
		if ppOmitContext(o) {
			return ppWithinBudget(o)
		}
		if o.Offline == 0 || len(o.Rows) == 0 || o.Rows[len(o.Rows)-1].State != "OFFLINE" {
			return false
		}
		// ignored: The same immutable row was serialized successfully by the quota check above.
		last, _ := marshalStoredPPRow(o, o.Rows[len(o.Rows)-1])
		rowsBytes -= len(last)
		o.Rows = o.Rows[:len(o.Rows)-1]
		o.Offline--
		o.Count--
		o.Bytes = 0
	}
	return false
}

func stabilizePPMetadataBytes(o *equipment.PPObservation, rowsBytes int) bool {
	for iteration := 0; iteration < 16; iteration++ {
		b, e := json.Marshal(o)
		if e != nil || len(b) > 16384 {
			return false
		}
		n := rowsBytes + len(b)
		if n == o.Bytes {
			return true
		}
		o.Bytes = n
	}
	return false
}

func ppOmitContext(o *equipment.PPObservation) bool {
	removed := false
	for i := range o.Rows {
		if o.Rows[i].Context != nil {
			o.Rows[i].Context = nil
			removed = true
		}
	}
	if removed {
		o.ContextOmitted = true
		o.Bytes = 0
	}
	return removed
}
