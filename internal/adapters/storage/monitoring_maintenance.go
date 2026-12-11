package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
)

const contextCompactionBatch = 256

// MaintainMonitoring rolls up old context entries while releasing the company
// lock between batches. The old and new binaries read the same table.
func (s *Store) MaintainMonitoring(ctx context.Context, active func(context.Context) (string, bool)) {
	tick := time.NewTimer(0)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			wait := time.Minute
			if company, ok := active(ctx); ok {
				if s.maintainMonitoringBatch(ctx, company, time.Now()) {
					wait = 25 * time.Millisecond
				}
			}
			tick.Reset(wait)
		}
	}
}

func (s *Store) maintainMonitoringBatch(ctx context.Context, company string, now time.Time) bool {
	var more bool
	code := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		cut := now.Add(-7 * 24 * time.Hour).Unix()
		compacted, err := compactContextSamples(ctx, tx, cut)
		if err != nil {
			return equipment.Unavailable
		}
		more = compacted == contextCompactionBatch
		if !more {
			if err = monitoringGC(ctx, tx, now); err != nil {
				return equipment.Unavailable
			}
		}
		return equipment.OK
	})
	return code == equipment.OK && more
}

func compactContextSamples(ctx context.Context, tx *sql.Tx, cut int64) (int64, error) {
	// The legacy rows selected again for DELETE cannot change in this
	// transaction. Hourly keys are outside the legacy UUID namespace.
	const legacy = "SELECT rowid FROM device_context_samples WHERE observation_id NOT GLOB 'hour:*' ORDER BY rowid LIMIT ?"
	// ignored: only the error is needed; the removed legacy rows determine the batch size.
	_, err := tx.ExecContext(ctx, `INSERT INTO device_context_samples
		SELECT device_id,context,printf('hour:%s:%d',context,at/3600),at,service,vlan,sessions
		FROM device_context_samples WHERE rowid IN (`+legacy+`) AND at>=?`+mergeContextPeak,
		contextCompactionBatch, cut)
	if err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM device_context_samples WHERE rowid IN ("+legacy+")", contextCompactionBatch)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
