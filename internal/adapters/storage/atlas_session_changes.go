package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"time"
)

func recordAtlasSessionChanges(
	ctx context.Context, tx *sql.Tx, previous, current *equipment.PPObservation,
) (int, error) {
	if previous == nil || current == nil {
		return 0, nil
	}
	var linked int
	err := tx.QueryRowContext(ctx, "SELECT 1 FROM atlas_link WHERE id=1").Scan(&linked)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	links, err := loadConcentratorRadioLinksTx(ctx, tx, current.DeviceID)
	if err != nil {
		return 0, err
	}
	reasons, err := loadRecentPPPReasonsTx(ctx, tx, current.DeviceID, previous.Provenance.Ended)
	if err != nil {
		return 0, err
	}
	changes := atlassync.BuildSessionChanges(atlassync.SessionDiffInput{
		ConcentratorID: current.DeviceID,
		Previous:       previous.Rows,
		Current:        current.Rows,
		ObservedAt:     current.Provenance.Ended,
		Links:          links,
		Reasons:        reasons,
		Hash:           atlasSHA256Hex,
	})
	if len(changes) == 0 {
		return 0, nil
	}
	if err = insertAtlasSessionChangesTx(ctx, tx, changes); err != nil {
		return 0, err
	}
	return len(changes), nil
}

func loadConcentratorRadioLinksTx(ctx context.Context, tx *sql.Tx, deviceID string) ([]equipment.RadioLink, error) {
	rows, err := tx.QueryContext(ctx, "SELECT body FROM radio_links WHERE concentrator_id=?", deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []equipment.RadioLink
	for rows.Next() {
		var body string
		var link equipment.RadioLink
		if err = rows.Scan(&body); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(body), &link) == nil {
			out = append(out, link)
		}
	}
	return out, rows.Err()
}

func loadRecentPPPReasonsTx(ctx context.Context, tx *sql.Tx, deviceID, sinceRaw string) (map[string]string, error) {
	since := sinceRaw
	if ts, err := time.Parse(time.RFC3339Nano, sinceRaw); err == nil {
		since = ts.UTC().Add(-2 * time.Minute).Format(time.RFC3339)
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT login, reason FROM ppp_log_reasons WHERE device_id=? AND at>=? ORDER BY at ASC",
		deviceID, since,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var login, reason string
		if err = rows.Scan(&login, &reason); err != nil {
			return nil, err
		}
		out[login] = reason
	}
	return out, rows.Err()
}

func atlasSHA256Hex(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}
