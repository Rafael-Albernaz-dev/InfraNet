package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func reconcileConnectivityEvents(ctx context.Context, tx *sql.Tx, snap pulse.Snapshot, at time.Time) error {
	if snap.Network != pulse.NetworkOK {
		return nil
	}
	if err := saveConnectivityEvent(ctx, tx, pulse.EventEdgeNoResponse, snap.EdgeDownSince, at); err != nil {
		return err
	}
	return saveConnectivityEvent(ctx, tx, pulse.EventGatewayNoResponse, snap.GatewayDownSince, at)
}

func saveConnectivityEvent(ctx context.Context, tx *sql.Tx, kind string, since, at time.Time) error {
	if since.IsZero() {
		// ignored: only the error matters when there is no open event to close.
		_, err := tx.ExecContext(ctx,
			"UPDATE collector_connectivity_events SET ended_at=? WHERE kind=? AND ended_at=''",
			equipment.PPTime(at), kind)
		return err
	}
	// ignored: an existing open event keeps its original start.
	_, err := tx.ExecContext(ctx,
		`INSERT INTO collector_connectivity_events(kind,started_at) VALUES(?,?)
		 ON CONFLICT(kind) WHERE ended_at='' DO NOTHING`, kind, equipment.PPTime(since))
	return err
}
