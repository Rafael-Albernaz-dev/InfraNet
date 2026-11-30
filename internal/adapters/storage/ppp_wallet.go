package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"log"
	"time"
)

const pppRemovalConfirmWindow = 2 * time.Minute

type secretRemovalState struct {
	missingAt string
	confirmed bool
}

type secretCatalogDiff struct {
	deviceID string
	endedAt  string
	limited  bool
	prev     map[string]equipment.PPPEntry
	curr     map[string]equipment.PPPEntry
}

func secretEntriesByLogin(entries []equipment.PPPEntry) map[string]equipment.PPPEntry {
	out := map[string]equipment.PPPEntry{}
	for _, e := range entries {
		if e.Kind == "secret" && e.Service != "l2tp" && e.Name != "" {
			out[e.Name] = e
		}
	}
	return out
}

func loadPreviousCatalogSecrets(
	ctx context.Context, q queryer, deviceID string,
) (map[string]equipment.PPPEntry, bool, error) {
	var body string
	err := q.QueryRowContext(ctx, "SELECT body FROM ppp_catalog WHERE device_id=?", deviceID).Scan(&body)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var entries []equipment.PPPEntry
	if err = json.Unmarshal([]byte(body), &entries); err != nil {
		return nil, false, err
	}
	return secretEntriesByLogin(entries), true, nil
}

func loadSecretRemovals(
	ctx context.Context, tx *sql.Tx, deviceID string,
) (map[string]secretRemovalState, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT login, missing_at, removed_at FROM ppp_secret_removals WHERE device_id=?", deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]secretRemovalState{}
	for rows.Next() {
		var login, missingAt string
		var removedAt sql.NullString
		if err = rows.Scan(&login, &missingAt, &removedAt); err != nil {
			return nil, err
		}
		out[login] = secretRemovalState{missingAt: missingAt, confirmed: removedAt.Valid && removedAt.String != ""}
	}
	return out, rows.Err()
}

func reconcileSecretRemovals(ctx context.Context, tx *sql.Tx, diff secretCatalogDiff) error {
	existing, err := loadSecretRemovals(ctx, tx, diff.deviceID)
	if err != nil {
		return err
	}
	changed, err := clearReturnedRemovals(ctx, tx, diff, existing)
	if err != nil {
		return err
	}
	added, err := insertPendingRemovals(ctx, tx, diff, existing)
	if err != nil {
		return err
	}
	var confirmed bool
	if !diff.limited {
		confirmed, err = confirmAgedRemovals(ctx, tx, diff, existing)
		if err != nil {
			return err
		}
	}
	if changed || added || confirmed {
		pending, removed := countRemovalStates(existing)
		log.Printf("ppp wallet device=%s pending=%d removed=%d", diff.deviceID, pending, removed)
	}
	return nil
}

func clearReturnedRemovals(
	ctx context.Context, tx *sql.Tx, diff secretCatalogDiff, existing map[string]secretRemovalState,
) (bool, error) {
	changed := false
	for login := range diff.curr {
		if existing[login].missingAt == "" {
			continue
		}
		// ignored: Only the SQL error is needed; existence was verified in the same transaction.
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM ppp_secret_removals WHERE device_id=? AND login=?", diff.deviceID, login); err != nil {
			return false, err
		}
		delete(existing, login)
		changed = true
	}
	return changed, nil
}

func insertPendingRemovals(
	ctx context.Context, tx *sql.Tx, diff secretCatalogDiff, existing map[string]secretRemovalState,
) (bool, error) {
	changed := false
	for login, entry := range diff.prev {
		if diff.curr[login].Name != "" || existing[login].missingAt != "" {
			continue
		}
		raw, err := json.Marshal(entry)
		if err != nil {
			return false, err
		}
		// ignored: Only the SQL error is needed; the primary key prevents duplicates.
		if _, err = tx.ExecContext(ctx,
			`INSERT INTO ppp_secret_removals(device_id,login,entry_json,missing_at,removed_at)
			 VALUES(?,?,?,?,NULL)`, diff.deviceID, login, string(raw), diff.endedAt); err != nil {
			return false, err
		}
		existing[login] = secretRemovalState{missingAt: diff.endedAt}
		changed = true
	}
	return changed, nil
}

func confirmAgedRemovals(
	ctx context.Context, tx *sql.Tx, diff secretCatalogDiff, existing map[string]secretRemovalState,
) (bool, error) {
	now, err := time.Parse(time.RFC3339Nano, diff.endedAt)
	if err != nil {
		return false, nil
	}
	changed := false
	for login, state := range existing {
		if state.confirmed || diff.curr[login].Name != "" {
			continue
		}
		missingTime, parseErr := time.Parse(time.RFC3339Nano, state.missingAt)
		if parseErr != nil || now.Sub(missingTime) < pppRemovalConfirmWindow {
			continue
		}
		// ignored: Only the SQL error is needed; pending state was verified in the same transaction.
		if _, err = tx.ExecContext(ctx,
			`UPDATE ppp_secret_removals SET removed_at=missing_at
			 WHERE device_id=? AND login=? AND removed_at IS NULL`, diff.deviceID, login); err != nil {
			return false, err
		}
		state.confirmed = true
		existing[login] = state
		changed = true
	}
	return changed, nil
}

func countRemovalStates(existing map[string]secretRemovalState) (int, int) {
	pending, removed := 0, 0
	for _, state := range existing {
		if state.confirmed {
			removed++
		} else {
			pending++
		}
	}
	return pending, removed
}

func (s *Store) ReadPPPRemovals(
	ctx context.Context, company, device string,
) ([]equipment.PPPEntry, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	rows, err := s.unit.QueryContext(ctx,
		`SELECT device_id, entry_json, missing_at FROM ppp_secret_removals
		 WHERE removed_at IS NOT NULL AND (?='' OR device_id=?)
		 ORDER BY removed_at DESC, login ASC`, device, device)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	out := []equipment.PPPEntry{}
	for rows.Next() {
		var devID, raw, missingAt string
		var entry equipment.PPPEntry
		if rows.Scan(&devID, &raw, &missingAt) != nil || json.Unmarshal([]byte(raw), &entry) != nil {
			return nil, equipment.Unavailable
		}
		entry.DeviceID = devID
		entry.State = "REMOVED"
		entry.At = missingAt
		out = append(out, entry)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return out, equipment.OK
}

func (s *Store) ReadPPPWallet(
	ctx context.Context, company, device string,
) (map[string]bool, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	return readPPPWallet(ctx, s.unit, device)
}

func readPPPWallet(ctx context.Context, q queryer, device string) (map[string]bool, equipment.Code) {
	secrets, exists, err := loadPreviousCatalogSecrets(ctx, q, device)
	if err != nil {
		return nil, equipment.Unavailable
	}
	if !exists {
		return nil, equipment.OK
	}
	wallet := make(map[string]bool, len(secrets))
	for login := range secrets {
		wallet[login] = true
	}
	rows, err := q.QueryContext(ctx,
		"SELECT login FROM ppp_secret_removals WHERE device_id=? AND removed_at IS NULL", device)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	for rows.Next() {
		var login string
		if rows.Scan(&login) != nil {
			return nil, equipment.Unavailable
		}
		if login != "" {
			wallet[login] = true
		}
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return wallet, equipment.OK
}
