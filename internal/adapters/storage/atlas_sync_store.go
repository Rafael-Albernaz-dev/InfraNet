package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"time"
)

type AtlasStateUpdate struct {
	KeyID              string
	State              string
	StateSince         string
	NextAttemptAt      string
	LastCallAt         string
	LastStatusCode     int
	LastError          string
	LastInventoryHash  string
	LastInventoryAt    string
	LastInventoryCount int
	LastSessionsAt     string
	LastSessionsCount  int
	LastEventsAt       string
}

func (s *Store) AtlasWake(ctx context.Context, company string) <-chan struct{} {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	return unit.atlasWake
}

// AtlasLinkChanged closes on the next committed link change, even during a sync.
func (s *Store) AtlasLinkChanged(ctx context.Context, company string) <-chan struct{} {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.atlasLinkChanged == nil {
		unit.atlasLinkChanged = make(chan struct{})
	}
	return unit.atlasLinkChanged
}

func (s *Store) notifyAtlasLinkChangedLocked() {
	if s.atlasLinkChanged != nil {
		close(s.atlasLinkChanged)
		s.atlasLinkChanged = nil
	}
}

func (s *Store) NotifyAtlasWake(ctx context.Context, company string) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	unit.notifyAtlasWakeLocked()
}

func (s *Store) notifyAtlasWakeLocked() {
	if s.atlasWake != nil {
		select {
		case s.atlasWake <- struct{}{}:
		default:
		}
	}
}

func (s *Store) AtlasVaultContext(ctx context.Context, company string) (string, []byte, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return "", nil, equipment.Changed
	}
	if unit.checkActive() != nil {
		return "", nil, equipment.Unavailable
	}
	var wrapped []byte
	err := unit.unit.QueryRowContext(ctx, "SELECT envelope FROM vault_key WHERE singleton=1").Scan(&wrapped)
	if err != nil && err != sql.ErrNoRows {
		return "", nil, equipment.Unavailable
	}
	return unit.installation, wrapped, equipment.OK
}

func (s *Store) ReadAtlasLink(ctx context.Context, company string) (*atlassync.LinkRecord, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return nil, equipment.Changed
	}
	if unit.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	return queryAtlasLink(ctx, unit.unit)
}

func queryAtlasLink(ctx context.Context, q queryer) (*atlassync.LinkRecord, equipment.Code) {
	const query = `SELECT collector_id, key_id, account_name, endpoint, sealed_private_key,
		sequence, state, linked_at, linked_by, state_since, next_attempt_at,
		last_call_at, last_status_code, last_error,
		last_inventory_hash, last_inventory_at, last_inventory_count,
		last_sessions_at, last_sessions_count, last_events_at, last_event_ids, live_read_not_found
		FROM atlas_link WHERE id=1`
	var rec atlassync.LinkRecord
	err := q.QueryRowContext(ctx, query).Scan(
		&rec.CollectorID, &rec.KeyID, &rec.AccountName, &rec.Endpoint, &rec.SealedPrivateKey,
		&rec.Sequence, &rec.State, &rec.LinkedAt, &rec.LinkedBy, &rec.StateSince, &rec.NextAttemptAt,
		&rec.LastCallAt, &rec.LastStatusCode, &rec.LastError,
		&rec.LastInventoryHash, &rec.LastInventoryAt, &rec.LastInventoryCount,
		&rec.LastSessionsAt, &rec.LastSessionsCount, &rec.LastEventsAt, &rec.LastEventIDs, &rec.LiveReadNotFound,
	)
	if err == sql.ErrNoRows {
		return nil, equipment.OK
	}
	if err != nil {
		return nil, equipment.Unavailable
	}
	return &rec, equipment.OK
}

func (s *Store) SaveAtlasLink(
	ctx context.Context, company string, rec atlassync.LinkRecord, newWrappedKey []byte,
) equipment.Code {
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
	if len(newWrappedKey) > 0 {
		// ignored: only the SQL error is needed.
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO vault_key VALUES(1,?)", newWrappedKey); err != nil {
			return equipment.Unavailable
		}
	}
	if rec.State == "" {
		rec.State = "VINCULADO"
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	const upsert = `INSERT INTO atlas_link(
		id, collector_id, key_id, account_name, endpoint, sealed_private_key,
		sequence, state, linked_at, linked_by, state_since, next_attempt_at,
		last_call_at, last_status_code, last_error,
		last_inventory_hash, last_inventory_at, last_inventory_count,
		last_sessions_at, last_sessions_count, last_events_at, last_event_ids, live_read_not_found, updated_at
	) VALUES(1,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET
		collector_id=excluded.collector_id, key_id=excluded.key_id,
		account_name=excluded.account_name, endpoint=excluded.endpoint,
		sealed_private_key=excluded.sealed_private_key, sequence=excluded.sequence,
		state=excluded.state, linked_at=excluded.linked_at, linked_by=excluded.linked_by,
		state_since=excluded.state_since, next_attempt_at=excluded.next_attempt_at,
		last_call_at=excluded.last_call_at, last_status_code=excluded.last_status_code,
		last_error=excluded.last_error, last_inventory_hash=excluded.last_inventory_hash,
		last_inventory_at=excluded.last_inventory_at, last_inventory_count=excluded.last_inventory_count,
		last_sessions_at=excluded.last_sessions_at, last_sessions_count=excluded.last_sessions_count,
		last_events_at=excluded.last_events_at, last_event_ids=excluded.last_event_ids,
		live_read_not_found=excluded.live_read_not_found, updated_at=excluded.updated_at`
	// ignored: only the SQL error is needed.
	_, err = tx.ExecContext(ctx, upsert,
		rec.CollectorID, rec.KeyID, rec.AccountName, rec.Endpoint, rec.SealedPrivateKey,
		rec.Sequence, rec.State, rec.LinkedAt, rec.LinkedBy, rec.StateSince, rec.NextAttemptAt,
		rec.LastCallAt, rec.LastStatusCode, rec.LastError,
		rec.LastInventoryHash, rec.LastInventoryAt, rec.LastInventoryCount,
		rec.LastSessionsAt, rec.LastSessionsCount, rec.LastEventsAt, rec.LastEventIDs, rec.LiveReadNotFound, nowStr,
	)
	if err != nil || tx.Commit() != nil {
		return equipment.Unavailable
	}
	unit.notifyAtlasLinkChangedLocked()
	return equipment.OK
}

func (s *Store) DeleteAtlasLink(ctx context.Context, company string) equipment.Code {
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
	for _, stmt := range []string{
		"DELETE FROM atlas_link",
		"DELETE FROM atlas_outbox_snapshots",
		"DELETE FROM atlas_outbox_events",
		"DELETE FROM atlas_outbox_session_changes",
		"DELETE FROM atlas_outbox_live_reads",
	} {
		// ignored: only the SQL error is needed.
		if _, err = tx.ExecContext(ctx, stmt); err != nil {
			return equipment.Unavailable
		}
	}
	if tx.Commit() != nil {
		return equipment.Unavailable
	}
	unit.notifyAtlasLinkChangedLocked()
	return equipment.OK
}

func (s *Store) AdvanceAtlasSequence(ctx context.Context, company string) (uint64, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return 0, equipment.Changed
	}
	if unit.checkActive() != nil {
		return 0, equipment.Unavailable
	}
	tx, err := unit.unit.BeginTx(ctx, nil)
	if err != nil {
		return 0, equipment.Unavailable
	}
	defer tx.Rollback()
	var seq uint64
	if err = tx.QueryRowContext(ctx, "SELECT sequence FROM atlas_link WHERE id=1").Scan(&seq); err != nil {
		return 0, equipment.Unavailable
	}
	seq++
	nowStr := time.Now().UTC().Format(time.RFC3339)
	// ignored: only the SQL error is needed.
	if _, err = tx.ExecContext(ctx, "UPDATE atlas_link SET sequence=?, updated_at=? WHERE id=1", seq, nowStr); err != nil {
		return 0, equipment.Unavailable
	}
	if tx.Commit() != nil {
		return 0, equipment.Unavailable
	}
	return seq, equipment.OK
}

func (s *Store) UpdateAtlasSyncState(ctx context.Context, company string, upd AtlasStateUpdate) equipment.Code {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	const stmt = `UPDATE atlas_link SET
		state=?, state_since=?, next_attempt_at=?, last_call_at=?, last_status_code=?, last_error=?,
		last_inventory_hash=?, last_inventory_at=?, last_inventory_count=?,
		last_sessions_at=?, last_sessions_count=?, last_events_at=?, updated_at=?
		WHERE id=1 AND key_id=?`
	// ignored: only the SQL error is needed.
	if _, err := unit.unit.ExecContext(ctx, stmt,
		upd.State, upd.StateSince, upd.NextAttemptAt, upd.LastCallAt, upd.LastStatusCode, upd.LastError,
		upd.LastInventoryHash, upd.LastInventoryAt, upd.LastInventoryCount,
		upd.LastSessionsAt, upd.LastSessionsCount, upd.LastEventsAt, nowStr, upd.KeyID,
	); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func (s *Store) UpdateAtlasEventsWatermark(ctx context.Context, company, lastEventsAt, lastEventIDs string) equipment.Code {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.Unavailable
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)
	// ignored: only the SQL error is needed.
	if _, err := unit.unit.ExecContext(ctx,
		"UPDATE atlas_link SET last_events_at=?, last_event_ids=?, updated_at=? WHERE id=1",
		lastEventsAt, lastEventIDs, nowStr,
	); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func (s *Store) AtlasStatus(ctx context.Context, company string, now time.Time) (atlassync.LinkStatus, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return atlassync.LinkStatus{}, equipment.Changed
	}
	if unit.checkActive() != nil {
		return atlassync.LinkStatus{}, equipment.Unavailable
	}
	rec, code := queryAtlasLink(ctx, unit.unit)
	if code != equipment.OK {
		return atlassync.LinkStatus{}, code
	}
	if rec == nil {
		return atlassync.LinkStatus{Linked: false, State: "NAO_VINCULADO"}, equipment.OK
	}
	summary, err := countAtlasOutbox(ctx, unit.unit, now)
	if err != nil {
		return atlassync.LinkStatus{}, equipment.Unavailable
	}
	return atlassync.LinkStatus{
		Linked:                true,
		CollectorID:           rec.CollectorID,
		KeyID:                 rec.KeyID,
		AccountName:           rec.AccountName,
		Endpoint:              rec.Endpoint,
		LinkedAt:              rec.LinkedAt,
		LinkedBy:              rec.LinkedBy,
		State:                 rec.State,
		StateSince:            rec.StateSince,
		NextAttemptAt:         rec.NextAttemptAt,
		LastCallAt:            rec.LastCallAt,
		LastStatusCode:        rec.LastStatusCode,
		LastError:             rec.LastError,
		LastSessionsAt:        rec.LastSessionsAt,
		LastSessionsCount:     rec.LastSessionsCount,
		LastInventoryAt:       rec.LastInventoryAt,
		LastInventoryCount:    rec.LastInventoryCount,
		PendingSessionsAt:     summary.PendingSessionsAt,
		PendingEvents:         summary.PendingEvents,
		PendingSessionChanges: summary.PendingChanges,
		QueueSize:             summary.Total,
		Sequence:              rec.Sequence,
		LiveReadNotFound:      rec.LiveReadNotFound,
	}, equipment.OK
}
