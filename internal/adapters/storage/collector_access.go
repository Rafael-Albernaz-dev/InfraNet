package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"infradesktop/internal/modules/access"
)

type collectorAccess struct {
	Users              []access.User
	Machines           []access.Machine
	RevokedMachineKeys [][]byte
	CollectionPaused   bool
	PausedCompanies    map[string]bool
}

func loadCollectorAccess(ctx context.Context, q queryer, st *access.State) error {
	var data []byte
	err := q.QueryRowContext(ctx, "SELECT state_json FROM collector_access WHERE id=1").Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var stored collectorAccess
	if err = json.Unmarshal(data, &stored); err != nil {
		return err
	}
	st.Users, st.Machines = stored.Users, stored.Machines
	st.CollectionPaused = stored.CollectionPaused
	st.PausedCompanies = stored.PausedCompanies
	st.RevokedMachineKeys = stored.RevokedMachineKeys
	return nil
}

func persistCollectorAccess(ctx context.Context, tx *sql.Tx, st access.State) error {
	if len(st.Users) == 0 && len(st.Machines) == 0 && len(st.RevokedMachineKeys) == 0 &&
		!st.CollectionPaused && len(st.PausedCompanies) == 0 {
		// ignored: the singleton may already be absent.
		_, err := tx.ExecContext(ctx, "DELETE FROM collector_access WHERE id=1")
		return err
	}
	data, err := json.Marshal(collectorAccess{
		Users: st.Users, Machines: st.Machines, RevokedMachineKeys: st.RevokedMachineKeys, CollectionPaused: st.CollectionPaused,
		PausedCompanies: st.PausedCompanies,
	})
	if err != nil {
		return err
	}
	// ignored: a zero row count means the persisted snapshot already matches.
	_, err = tx.ExecContext(ctx, `INSERT INTO collector_access(id,state_json) VALUES(1,?)
		ON CONFLICT(id) DO UPDATE SET state_json=excluded.state_json WHERE state_json<>excluded.state_json`, string(data))
	return err
}
