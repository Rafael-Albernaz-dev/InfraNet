package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"infradesktop/internal/modules/equipment"
)

const eventBackfillBatch = 256

func (s *Store) BackfillEventRecords(ctx context.Context, company string, batch int) (int, bool, equipment.Code) {
	if batch <= 0 || batch > eventBackfillBatch {
		batch = eventBackfillBatch
	}
	var copied int
	var done bool
	code := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		var err error
		copied, done, err = copyEventRecordBatch(ctx, tx, batch)
		if err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
	if code != equipment.OK {
		return 0, false, code
	}
	return copied, done, code
}

func copyEventRecordBatch(ctx context.Context, tx *sql.Tx, batch int) (int, bool, error) {
	for {
		var stream string
		var cursor int64
		err := tx.QueryRowContext(ctx,
			"SELECT stream,cursor FROM event_backfill WHERE done=0 ORDER BY stream LIMIT 1").Scan(&stream, &cursor)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, true, nil
		}
		if err != nil {
			return 0, false, err
		}
		copied, advanced, err := copyEventStreamBatch(ctx, tx, stream, cursor, batch)
		if err != nil || advanced {
			return copied, false, err
		}
	}
}

func eventBatchEnd(ctx context.Context, tx *sql.Tx, stream string, cursor int64, batch int) (int64, error) {
	switch stream {
	case "device_pulse_events", "device_equipment_events", "session_history", "network_events",
		"device_events", "ppp_secret_removals", "collector_connectivity_events":
	default:
		return 0, fmt.Errorf("unknown event stream %q", stream)
	}
	var last sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT MAX(rowid) FROM (SELECT rowid FROM "+stream+
		" WHERE rowid>? ORDER BY rowid LIMIT ?)", cursor, batch).Scan(&last)
	return last.Int64, err
}

func copyEventStreamBatch(ctx context.Context, tx *sql.Tx, stream string, cursor int64, batch int) (int, bool, error) {
	last, err := eventBatchEnd(ctx, tx, stream, cursor, batch)
	if err != nil {
		return 0, false, err
	}
	var copied int
	if last > cursor {
		copied, err = ingestEventRange(ctx, tx, stream, cursor, last)
		if err != nil {
			return 0, false, err
		}
	}
	// ignored: The cursor and events commit together; only the SQL error matters.
	_, err = tx.ExecContext(ctx, "UPDATE event_backfill SET done=?,cursor=? WHERE stream=?", last <= cursor, max(last, cursor), stream)
	return copied, last > cursor, err
}

func ingestEventRange(ctx context.Context, tx *sql.Tx, stream string, cursor, last int64) (int, error) {
	const pending = ` FROM legacy_event_rows l WHERE stream=? AND source_row>? AND source_row<=?
	 AND NOT EXISTS (SELECT 1 FROM event_records r WHERE r.source_key=l.stream||':'||l.source_row||':'||l.started_at)
	 AND NOT EXISTS (SELECT 1 FROM event_aliases a WHERE a.source_key=l.stream||':'||l.source_row||':'||l.started_at)`
	var copied int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*)"+pending, stream, cursor, last).Scan(&copied); err != nil {
		return 0, err
	}
	// ignored: SQLite reports zero affected rows for INSTEAD OF triggers.
	_, err := tx.ExecContext(ctx, "INSERT INTO event_record_ingest SELECT stream,source_row"+pending, stream, cursor, last)
	if err != nil {
		return 0, err
	}
	if stream == "device_events" || stream == "device_equipment_events" {
		// ignored: The port projection is populated by a trigger.
		_, err = tx.ExecContext(ctx, `INSERT INTO event_port_ingest
		 SELECT stream,source_row FROM legacy_event_rows WHERE stream=? AND source_row>? AND source_row<=? AND subject_kind='port'`,
			stream, cursor, last)
	}
	return copied, err
}

func (s *Store) MaintainEventRecords(ctx context.Context, active func(context.Context) (string, bool)) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			wait := time.Minute
			if company, ok := active(ctx); ok {
				// ignored: The worker only needs the completion checkpoint.
				_, done, code := s.BackfillEventRecords(ctx, company, eventBackfillBatch)
				if code == equipment.OK && !done {
					wait = 25 * time.Millisecond
				}
			}
			timer.Reset(wait)
		}
	}
}
