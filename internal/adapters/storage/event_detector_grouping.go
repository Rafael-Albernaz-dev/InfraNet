package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"infradesktop/internal/modules/equipment"
)

func (r *detectorRound) loadBurstParents(ctx context.Context, tx *sql.Tx) error {
	const query = `SELECT child.event_id,parent.event_id FROM device_pulse_events p
		JOIN network_events n ON n.id=p.burst_id AND n.kind='BURST'
		JOIN event_records child ON child.source_key='device_pulse_events:'||p.id||':'||p.started_at
		JOIN event_records parent ON parent.source_key='network_events:'||n.id||':'||n.started_at
		WHERE p.kind='OFFLINE' AND p.burst_id IS NOT NULL AND child.parent_id IS NULL AND p.started_at<=?`
	return detectorRows(ctx, tx, query, []any{equipment.PPTime(r.now)}, func(rows *sql.Rows) error {
		var child, parent string
		if err := rows.Scan(&child, &parent); err != nil {
			return err
		}
		r.parents[child] = parent
		return nil
	})
}

func (r *detectorRound) loadAPParents(ctx context.Context, tx *sql.Tx, args []any) error {
	pending, err := r.pendingSectors()
	if err != nil {
		return err
	}
	args = append(args, sql.Named("pending", string(pending)))
	const query = `WITH recent AS (` + detectorRecentDrops + `),
	links AS MATERIALIZED (
		SELECT h.id,` + detectorSessionID + ` AS child,h.disconnected_at,json_extract(l.body,'$.ap_id') AS ap
		FROM radio_links l CROSS JOIN recent h ON l.concentrator_id=h.device_id AND l.scope=:scope AND l.login=h.login
		WHERE json_extract(l.body,'$.confirmed_at')<=h.disconnected_at AND json_extract(l.body,'$.confirmed_at')<>''
		AND NOT EXISTS(SELECT 1 FROM event_records e WHERE e.event_id=` + detectorSessionID + ` AND e.parent_id IS NOT NULL)
	), matches AS (
		SELECT h.id,h.child,p.event_id AS parent,p.legacy_kind<>'OFFLINE' AS secondary,
			abs(unixepoch(p.started_at)-unixepoch(h.disconnected_at)) AS distance
		FROM links h JOIN event_records p ON p.device_id=h.ap
			AND p.legacy_kind IN ('OFFLINE','AP_CLIENTS_LOST','SECTOR_EMPTY')
		WHERE p.started_at<=:now AND p.started_at BETWEEN
			strftime('%Y-%m-%dT%H:%M:%SZ',h.disconnected_at,'-121 seconds') AND
			strftime('%Y-%m-%dT%H:%M:%SZ',h.disconnected_at,'+121 seconds')
		UNION ALL
		SELECT h.id,h.child,json_extract(p.value,'$.ID'),1,
			abs(unixepoch(json_extract(p.value,'$.At'))-unixepoch(h.disconnected_at))
		FROM links h CROSS JOIN json_each(:pending) p WHERE json_extract(p.value,'$.Device')=h.ap
	), ranked AS (
		SELECT child,parent,ROW_NUMBER() OVER(PARTITION BY id ORDER BY distance,secondary,parent) AS rank
		FROM matches WHERE distance<=120
	)
	SELECT child,parent FROM ranked WHERE rank=1`
	return detectorRows(ctx, tx, query, args, func(rows *sql.Rows) error {
		var child, parent string
		if err := rows.Scan(&child, &parent); err != nil {
			return err
		}
		r.parents[child] = parent
		return nil
	})
}

func (r *detectorRound) pendingSectors() ([]byte, error) {
	type sector struct{ ID, Device, At string }
	items := []sector{}
	for _, v := range r.signals {
		// ignored: Only a new sector episode needs a provisional parent ID.
		if _, open := r.open[v.key()]; v.rule == emptySector && !open {
			items = append(items, sector{detectorEventID(v), v.device, equipment.PPTime(v.first)})
		}
	}
	return json.Marshal(items)
}

func writeDetectorParents(ctx context.Context, tx *sql.Tx, parents map[string]string) error {
	const query = `UPDATE event_records SET parent_id=?,revision=revision+1
		WHERE event_id=? AND parent_id IS NULL AND EXISTS(SELECT 1 FROM event_records WHERE event_id=?)`
	for child, parent := range parents {
		// ignored: A parent or child may have expired between the read and the write.
		if _, err := tx.ExecContext(ctx, query, parent, child, parent); err != nil {
			return err
		}
	}
	return nil
}
