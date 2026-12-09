package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"time"
)

const (
	MaxEventsPerCall         = 5000
	MaxSessionChangesPerCall = 5000
	MaxLiveReadsPerCall      = 100
)

type AtlasPendingBatch struct {
	SessionsSnapshotID  string
	SessionsParts       []atlassync.SessionsSnapshot
	InventorySnapshotID string
	InventoryParts      []atlassync.InventorySnapshot
	Events              []atlassync.EventItem
	SessionChanges      []atlassync.SessionChange
	LiveReadResults     []atlassync.LiveReadResult
	LiveReadExpiresAt   time.Time
	HasMore             bool
}

type AtlasOutboxAck struct {
	SessionsSnapshotID  string
	InventorySnapshotID string
	EventIDs            []string
	ChangeIDs           []string
	LiveReadRequestIDs  []string
}

func (s *Store) PutAtlasSessionsSnapshot(
	ctx context.Context, company string, parts []atlassync.SessionsSnapshot,
) equipment.Code {
	if len(parts) == 0 {
		return equipment.OK
	}
	raw, err := json.Marshal(parts)
	if err != nil {
		return equipment.Unavailable
	}
	return s.putAtlasSnapshot(ctx, company, "sessions", parts[0].SnapshotID, parts[0].ObservedAt, string(raw))
}

func (s *Store) PutAtlasInventorySnapshot(
	ctx context.Context, company string, parts []atlassync.InventorySnapshot,
) equipment.Code {
	if len(parts) == 0 {
		return equipment.OK
	}
	raw, err := json.Marshal(parts)
	if err != nil {
		return equipment.Unavailable
	}
	return s.putAtlasSnapshot(ctx, company, "inventory", parts[0].SnapshotID, parts[0].ObservedAt, string(raw))
}

func (s *Store) putAtlasSnapshot(
	ctx context.Context, company, kind, snapID, obsAt, payload string,
) equipment.Code {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	const stmt = `INSERT INTO atlas_outbox_snapshots(kind, snapshot_id, observed_at, payload_json, updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(kind) DO UPDATE SET
			snapshot_id=excluded.snapshot_id, observed_at=excluded.observed_at,
			payload_json=excluded.payload_json, updated_at=excluded.updated_at`
	// ignored: only the SQL error is needed.
	if _, err := unit.unit.ExecContext(ctx, stmt, kind, snapID, obsAt, payload, nowStr); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func (s *Store) AddAtlasEvents(ctx context.Context, company string, items []atlassync.EventItem) equipment.Code {
	if len(items) == 0 {
		return equipment.OK
	}
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	tx, err := unit.unit.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	for _, ev := range items {
		raw, err := json.Marshal(ev)
		if err != nil {
			return equipment.Unavailable
		}
		// ignored: only the SQL error is needed.
		if _, err = tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO atlas_outbox_events(event_id, started_at, payload_json, created_at) VALUES(?,?,?,?)",
			ev.EventID, ev.StartedAt, string(raw), nowStr,
		); err != nil {
			return equipment.Unavailable
		}
	}
	if tx.Commit() != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func (s *Store) AddAtlasSessionChanges(ctx context.Context, company string, items []atlassync.SessionChange) equipment.Code {
	if len(items) == 0 {
		return equipment.OK
	}
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	tx, err := unit.unit.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	if err = insertAtlasSessionChangesTx(ctx, tx, items); err != nil {
		return equipment.Unavailable
	}
	if tx.Commit() != nil {
		return equipment.Unavailable
	}
	unit.notifyAtlasWakeLocked()
	return equipment.OK
}

func insertAtlasSessionChangesTx(ctx context.Context, tx *sql.Tx, items []atlassync.SessionChange) error {
	nowStr := time.Now().UTC().Format(time.RFC3339)
	for _, ch := range items {
		raw, err := json.Marshal(ch)
		if err != nil {
			return err
		}
		// ignored: only the SQL error is needed.
		if _, err = tx.ExecContext(ctx,
			"INSERT OR IGNORE INTO atlas_outbox_session_changes(change_id, at, payload_json, created_at) VALUES(?,?,?,?)",
			ch.ChangeID, ch.At, string(raw), nowStr,
		); err != nil {
			return err
		}
	}
	return nil
}

type AtlasLiveRead struct {
	Result    atlassync.LiveReadResult
	ExpiresAt time.Time
	KeyID     string
}

type storedAtlasRead struct {
	Result  atlassync.LiveReadResult `json:"result"`
	Expires int64                    `json:"expires_ns"`
	KeyID   string                   `json:"key_id"`
}

func (s *Store) AddAtlasLiveReadResults(ctx context.Context, company string, items []AtlasLiveRead) equipment.Code {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	tx, err := unit.unit.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	var keyID string
	if err = tx.QueryRowContext(ctx, "SELECT key_id FROM atlas_link WHERE id=1").Scan(&keyID); err != nil {
		return equipment.Changed
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	for _, item := range items {
		if item.KeyID != keyID {
			return equipment.Changed
		}
		if err = insertAtlasLiveRead(ctx, tx, item, createdAt); err != nil {
			return equipment.Unavailable
		}
	}
	if tx.Commit() != nil {
		return equipment.Unavailable
	}
	unit.notifyAtlasWakeLocked()
	return equipment.OK
}

func insertAtlasLiveRead(ctx context.Context, tx *sql.Tx, item AtlasLiveRead, createdAt string) error {
	raw, err := json.Marshal(storedAtlasRead{Result: item.Result, KeyID: item.KeyID, Expires: item.ExpiresAt.UnixNano()})
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx,
		"INSERT OR IGNORE INTO atlas_outbox_live_reads(request_id, payload_json, created_at) VALUES(?,?,?)",
		item.Result.RequestID, string(raw), createdAt,
	)
	if err != nil || item.Result.Status != atlassync.LiveReadNotFound {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	// ignored: Only the SQL error is needed to count a new, definitive negative.
	_, err = tx.ExecContext(ctx, "UPDATE atlas_link SET live_read_not_found=live_read_not_found+1 WHERE id=1")
	return err
}

func (s *Store) LoadAtlasOutbox(ctx context.Context, company string, now time.Time) (AtlasPendingBatch, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return AtlasPendingBatch{}, equipment.Changed
	}
	if unit.checkActive() != nil {
		return AtlasPendingBatch{}, equipment.Unavailable
	}
	if err := pruneAtlasOutbox(ctx, unit.unit, now); err != nil {
		return AtlasPendingBatch{}, equipment.Unavailable
	}
	var out AtlasPendingBatch
	if err := loadAtlasSnapshots(ctx, unit.unit, &out); err != nil {
		return AtlasPendingBatch{}, equipment.Unavailable
	}
	if err := loadAtlasEventsOutbox(ctx, unit.unit, &out); err != nil {
		return AtlasPendingBatch{}, equipment.Unavailable
	}
	if err := loadAtlasChangesOutbox(ctx, unit.unit, &out); err != nil {
		return AtlasPendingBatch{}, equipment.Unavailable
	}
	if err := loadAtlasLiveReadsOutbox(ctx, unit.unit, &out); err != nil {
		return AtlasPendingBatch{}, equipment.Unavailable
	}
	return out, equipment.OK
}

func pruneAtlasOutbox(ctx context.Context, db *sql.DB, now time.Time) error {
	cutoff := now.UTC().Add(-atlassync.EventRetention).Format(time.RFC3339)
	// ignored: only the SQL error is needed.
	if _, err := db.ExecContext(ctx, "DELETE FROM atlas_outbox_events WHERE started_at < ?", cutoff); err != nil {
		return err
	}
	// ignored: only the SQL error is needed.
	if _, err := db.ExecContext(ctx, "DELETE FROM atlas_outbox_session_changes WHERE at < ?", cutoff); err != nil {
		return err
	}
	// Legacy results have no deadline and cannot be sent safely after upgrading.
	// ignored: only the SQL error is needed.
	_, err := db.ExecContext(ctx, `DELETE FROM atlas_outbox_live_reads
		WHERE COALESCE(json_extract(payload_json, '$.expires_ns'), 0) <= ?
		OR json_extract(payload_json, '$.key_id') IS NOT (SELECT key_id FROM atlas_link WHERE id=1)`, now.UnixNano())
	return err
}

type atlasOutboxSummary struct {
	Total             int
	PendingSessionsAt string
	PendingEvents     int
	PendingChanges    int
}

func countAtlasOutbox(ctx context.Context, db *sql.DB, now time.Time) (atlasOutboxSummary, error) {
	if err := pruneAtlasOutbox(ctx, db, now); err != nil {
		return atlasOutboxSummary{}, err
	}
	var snaps, evs, chs, lrs int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM atlas_outbox_snapshots").Scan(&snaps); err != nil {
		return atlasOutboxSummary{}, err
	}
	var sessionsAt string
	if err := db.QueryRowContext(ctx,
		"SELECT observed_at FROM atlas_outbox_snapshots WHERE kind='sessions'",
	).Scan(&sessionsAt); err != nil && err != sql.ErrNoRows {
		return atlasOutboxSummary{}, err
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM atlas_outbox_events").Scan(&evs); err != nil {
		return atlasOutboxSummary{}, err
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM atlas_outbox_session_changes").Scan(&chs); err != nil {
		return atlasOutboxSummary{}, err
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM atlas_outbox_live_reads").Scan(&lrs); err != nil {
		return atlasOutboxSummary{}, err
	}
	return atlasOutboxSummary{
		Total:             snaps + evs + chs + lrs,
		PendingSessionsAt: sessionsAt,
		PendingEvents:     evs,
		PendingChanges:    chs,
	}, nil
}

func loadAtlasSnapshots(ctx context.Context, db *sql.DB, out *AtlasPendingBatch) error {
	rows, err := db.QueryContext(ctx, "SELECT kind, snapshot_id, payload_json FROM atlas_outbox_snapshots")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, snapID, body string
		if err = rows.Scan(&kind, &snapID, &body); err != nil {
			return err
		}
		if kind == "sessions" {
			var parts []atlassync.SessionsSnapshot
			if err = json.Unmarshal([]byte(body), &parts); err != nil {
				return err
			}
			out.SessionsSnapshotID = snapID
			out.SessionsParts = parts
		} else if kind == "inventory" {
			var parts []atlassync.InventorySnapshot
			if err = json.Unmarshal([]byte(body), &parts); err != nil {
				return err
			}
			out.InventorySnapshotID = snapID
			out.InventoryParts = parts
		}
	}
	return rows.Err()
}

func loadAtlasEventsOutbox(ctx context.Context, db *sql.DB, out *AtlasPendingBatch) error {
	rows, err := db.QueryContext(ctx,
		"SELECT payload_json FROM atlas_outbox_events ORDER BY started_at ASC, event_id ASC LIMIT ?",
		MaxEventsPerCall+1,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Events) >= MaxEventsPerCall {
			out.HasMore = true
			break
		}
		var body string
		var item atlassync.EventItem
		if err = rows.Scan(&body); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(body), &item); err != nil {
			return err
		}
		out.Events = append(out.Events, item)
	}
	return rows.Err()
}

func loadAtlasChangesOutbox(ctx context.Context, db *sql.DB, out *AtlasPendingBatch) error {
	rows, err := db.QueryContext(ctx,
		"SELECT payload_json FROM atlas_outbox_session_changes ORDER BY at ASC, change_id ASC LIMIT ?",
		MaxSessionChangesPerCall+1,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.SessionChanges) >= MaxSessionChangesPerCall {
			out.HasMore = true
			break
		}
		var body string
		var item atlassync.SessionChange
		if err = rows.Scan(&body); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(body), &item); err != nil {
			return err
		}
		out.SessionChanges = append(out.SessionChanges, item)
	}
	return rows.Err()
}

func loadAtlasLiveReadsOutbox(ctx context.Context, db *sql.DB, out *AtlasPendingBatch) error {
	rows, err := db.QueryContext(ctx,
		"SELECT payload_json FROM atlas_outbox_live_reads ORDER BY created_at ASC, request_id ASC LIMIT ?",
		MaxLiveReadsPerCall+1,
	)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.LiveReadResults) >= MaxLiveReadsPerCall {
			out.HasMore = true
			break
		}
		var body string
		var item storedAtlasRead
		if err = rows.Scan(&body); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(body), &item); err != nil {
			return err
		}
		out.LiveReadResults = append(out.LiveReadResults, item.Result)
		expires := time.Unix(0, item.Expires)
		if out.LiveReadExpiresAt.IsZero() || expires.Before(out.LiveReadExpiresAt) {
			out.LiveReadExpiresAt = expires
		}
	}
	return rows.Err()
}

func (s *Store) AckAtlasOutbox(ctx context.Context, company string, ack AtlasOutboxAck) equipment.Code {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	tx, err := unit.unit.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	if ack.SessionsSnapshotID != "" {
		// ignored: only the SQL error is needed.
		if _, err = tx.ExecContext(ctx,
			"DELETE FROM atlas_outbox_snapshots WHERE kind='sessions' AND snapshot_id=?", ack.SessionsSnapshotID,
		); err != nil {
			return equipment.Unavailable
		}
	}
	if ack.InventorySnapshotID != "" {
		// ignored: only the SQL error is needed.
		if _, err = tx.ExecContext(ctx,
			"DELETE FROM atlas_outbox_snapshots WHERE kind='inventory' AND snapshot_id=?", ack.InventorySnapshotID,
		); err != nil {
			return equipment.Unavailable
		}
	}
	if err = deleteOutboxIDs(ctx, tx, "atlas_outbox_events", "event_id", ack.EventIDs); err != nil {
		return equipment.Unavailable
	}
	if err = deleteOutboxIDs(ctx, tx, "atlas_outbox_session_changes", "change_id", ack.ChangeIDs); err != nil {
		return equipment.Unavailable
	}
	if err = deleteOutboxIDs(ctx, tx, "atlas_outbox_live_reads", "request_id", ack.LiveReadRequestIDs); err != nil {
		return equipment.Unavailable
	}
	if tx.Commit() != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func deleteOutboxIDs(ctx context.Context, tx *sql.Tx, table, col string, ids []string) error {
	for _, id := range ids {
		// ignored: only the SQL error is needed.
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+col+"=?", id); err != nil {
			return err
		}
	}
	return nil
}
