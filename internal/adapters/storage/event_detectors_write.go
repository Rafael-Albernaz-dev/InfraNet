package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (r *detectorRound) persist(ctx context.Context, tx *sql.Tx) error {
	for _, v := range r.signals {
		if err := r.writeSignal(ctx, tx, v); err != nil {
			return err
		}
	}
	for _, k := range r.quiet {
		if err := closeDetectorEpisode(ctx, tx, r.open[k], r.now); err != nil {
			return err
		}
	}
	return writeDetectorParents(ctx, tx, r.parents)
}

func (r *detectorRound) writeSignal(ctx context.Context, tx *sql.Tx, v detectorSignal) error {
	e, open := r.open[v.key()]
	switch {
	case v.point || !open:
		return openDetectorEpisode(ctx, tx, v)
	case v.clear:
		return closeDetectorEpisode(ctx, tx, e, r.now)
	default:
		return extendDetectorEpisode(ctx, tx, e, v)
	}
}

func openDetectorEpisode(ctx context.Context, tx *sql.Tx, v detectorSignal) error {
	const query = `INSERT INTO event_records(event_id,source_key,device_id,type,legacy_kind,subject_kind,subject,
		started_at,last_seen_at,state,ended_at,count,source,in_maintenance,severity,severity_reason,confidence,reason_code)
		SELECT :id,:id,d.id,:type,:kind,:subjectKind,:subject,:first,:last,:state,:ended,:count,'collector',
			COALESCE(unixepoch(d.maintenance_until)>unixepoch(:last),0),
			CASE WHEN unixepoch(d.maintenance_until)>unixepoch(:last) THEN 'low' ELSE 'medium' END,
			CASE WHEN unixepoch(d.maintenance_until)>unixepoch(:last) THEN 'Equipamento em manutenção programada.' ELSE :reason END,
			'confirmed',CASE WHEN unixepoch(d.maintenance_until)>unixepoch(:last) THEN 'in_maintenance' ELSE '' END
		FROM devices d WHERE d.id=:device AND d.purged_at='' AND d.trashed_at=''
		AND (:state='point' OR NOT EXISTS(SELECT 1 FROM event_records e WHERE e.device_id=d.id AND e.legacy_kind=:kind
			AND e.subject=:subject AND e.source_key LIKE 'detector:%' AND (e.state='open' OR e.ended_at>=:last)))
		ON CONFLICT(source_key) DO NOTHING`
	state, ended := equipment.EventOpen, ""
	if v.point {
		state, ended = equipment.EventPoint, equipment.PPTime(v.last)
	}
	id := detectorEventID(v)
	result, err := tx.ExecContext(ctx, query, sql.Named("id", id), sql.Named("type", v.rule.eventType), sql.Named("kind", v.rule.kind),
		sql.Named("subjectKind", v.rule.subjectKind), sql.Named("subject", v.subject), sql.Named("device", v.device),
		sql.Named("first", equipment.PPTime(v.first)), sql.Named("last", equipment.PPTime(v.last)), sql.Named("state", state),
		sql.Named("ended", ended), sql.Named("count", v.count), sql.Named("reason", v.rule.reason))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	return saveDetectorProof(ctx, tx, id, v.proof)
}

func extendDetectorEpisode(ctx context.Context, tx *sql.Tx, e detectorEpisode, v detectorSignal) error {
	const query = `UPDATE event_records SET last_seen_at=?,count=?,revision=revision+1
		WHERE event_id=? AND state='open' AND revision=?`
	count := max(e.count, v.count)
	if v.rule == clientFlapping || v.rule == portFlapping || v.rule == pppAuthRefused {
		count = e.count
		for _, p := range v.proof {
			if p.at.After(e.last) {
				count++
			}
		}
	}
	result, err := tx.ExecContext(ctx, query, equipment.PPTime(v.last), count, e.id, e.revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	return saveDetectorProof(ctx, tx, e.id, v.proof)
}

func closeDetectorEpisode(ctx context.Context, tx *sql.Tx, e detectorEpisode, end time.Time) error {
	const query = `UPDATE event_records SET ended_at=?,state='closed',revision=revision+1
		WHERE event_id=? AND state='open' AND revision=?`
	// ignored: Only the SQL error is needed; revisions protect against stale snapshots.
	_, err := tx.ExecContext(ctx, query, equipment.PPTime(end), e.id, e.revision)
	return err
}

func saveDetectorProof(ctx context.Context, tx *sql.Tx, id string, proof []detectorProof) error {
	const query = `INSERT INTO event_evidence(event_id,at,source,summary)
		VALUES(?,?,'collector',?) ON CONFLICT DO NOTHING`
	for _, p := range proof {
		// ignored: An identical fact may support several successive readings of the same episode.
		if _, err := tx.ExecContext(ctx, query, id, equipment.PPTime(p.at), p.summary); err != nil {
			return err
		}
	}
	return nil
}
