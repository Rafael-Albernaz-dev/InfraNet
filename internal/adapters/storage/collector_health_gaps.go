package storage

import (
	"context"

	"infradesktop/internal/modules/pulse"
)

// Only a minute with no ping or reading anywhere in this company is a
// collection-wide gap. This alone cannot establish why collection stopped.
const silentMinutesSQL = `WITH RECURSIVE minutes(t) AS (
 SELECT ? UNION ALL SELECT t+60 FROM minutes WHERE t+60<?
) SELECT t FROM minutes WHERE NOT EXISTS (
 SELECT 1 FROM collector_samples WHERE at_bucket>=t AND at_bucket<t+60
)`

// Search only event intervals. A recorded failure is an attempt, not a missing
// sample. An interval is evidence only for minutes without that device's reading.
const missingEventMinutesSQL = `WITH RECURSIVE periods(id,kind,t,stop) AS (
 SELECT device_id,kind,max(?,unixepoch(started_at)/60*60),min(?,coalesce(unixepoch(ended_at),?))
 FROM device_pulse_events WHERE kind IN ('OFFLINE','READ_FAILING')
 AND (ended_at='' OR unixepoch(ended_at)>?) AND unixepoch(started_at)<?
 UNION ALL SELECT id,kind,t+60,stop FROM periods WHERE t+60<stop
) SELECT id,t,max(kind='OFFLINE') FROM periods
WHERE t<stop AND NOT EXISTS (
 SELECT 1 FROM collector_samples WHERE kind='metric' AND device_id=id AND at_bucket=t
) GROUP BY id,t`

func explainMetricGaps(ctx context.Context, db queryer, in healthAssemblyInput, out *pulse.CollectorHealth) error {
	if out.Metric24h.Gaps == 0 {
		return nil
	}
	first, after, _ := pulse.SampleCoverageSlots(in.start24, in.end, 60) // ignored: only complete minute boundaries are needed.
	silent, err := silentMinutes(ctx, db, first, after)
	if err != nil {
		return err
	}
	eligible := map[string]bool{}
	for _, d := range in.rows {
		st := in.samples[d.id]
		// Slower schedules have no recorded phase. Do not guess which minute was due.
		if st != nil && st.inMetricCohort && d.credID != "" && d.policy.ReadSeconds == 60 {
			eligible[d.id] = true
		}
	}
	reasons := pulse.GapReasons{NoSamples: int64(len(silent)) * int64(len(eligible))}
	rows, err := db.QueryContext(ctx, missingEventMinutesSQL, first, after, after, first, after)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var minute int64
		var offline bool
		if err := rows.Scan(&id, &minute, &offline); err != nil {
			return err
		}
		if silent[minute] || !eligible[id] {
			continue
		}
		if offline {
			reasons.Offline++
		} else {
			reasons.ReadFailing++
		}
	}
	out.ExplainedGaps = reasons.NoSamples + reasons.Offline + reasons.ReadFailing
	reasons.Unknown = out.Metric24h.Gaps - out.ExplainedGaps
	out.GapReasons = reasons
	return rows.Err()
}

func silentMinutes(ctx context.Context, db queryer, first, after int64) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, silentMinutesSQL, first, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	silent := map[int64]bool{}
	for rows.Next() {
		var minute int64
		if err := rows.Scan(&minute); err != nil {
			return nil, err
		}
		silent[minute] = true
	}
	return silent, rows.Err()
}
