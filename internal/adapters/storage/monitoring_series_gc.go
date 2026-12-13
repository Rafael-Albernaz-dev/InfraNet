package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

// monitoringSeriesBytesLimit caps M3 time-series disk usage (default 1 GiB; overridable in tests).
var monitoringSeriesBytesLimit int64 = 1024 * 1024 * 1024

const (
	estDeviceBucketBytes = int64(265)
	estIfaceBucketBytes  = int64(102)
)

// monitoringSeriesGC compacts 10s/1h -> 60s/48h -> 300s/7d -> 3600s/30d and enforces quota.
func monitoringSeriesGC(ctx context.Context, tx *sql.Tx, at time.Time) error {
	tenSecCut, minCut, fiveMinCut, hourCut := monitoring.SeriesRetentionCutoffs(at)
	if err := compactDeviceBuckets(ctx, tx, 60, 300, minCut); err != nil {
		return err
	}
	if err := compactDeviceBuckets(ctx, tx, 300, 3600, fiveMinCut); err != nil {
		return err
	}
	if err := compactInterfaceBuckets(ctx, tx, 60, 300, minCut); err != nil {
		return err
	}
	if err := compactInterfaceBuckets(ctx, tx, 300, 3600, fiveMinCut); err != nil {
		return err
	}
	for _, stmt := range []struct {
		sql string
		cut int64
	}{
		{"DELETE FROM monitoring_device_buckets WHERE resolution=10 AND bucket<?", tenSecCut},
		{"DELETE FROM monitoring_device_buckets WHERE resolution=60 AND bucket<?", minCut},
		{"DELETE FROM monitoring_device_buckets WHERE resolution=300 AND bucket<?", fiveMinCut},
		{"DELETE FROM monitoring_device_buckets WHERE resolution=3600 AND bucket<?", hourCut},
		{"DELETE FROM monitoring_interface_buckets WHERE resolution=10 AND bucket<?", tenSecCut},
		{"DELETE FROM monitoring_interface_buckets WHERE resolution=60 AND bucket<?", minCut},
		{"DELETE FROM monitoring_interface_buckets WHERE resolution=300 AND bucket<?", fiveMinCut},
		{"DELETE FROM monitoring_interface_buckets WHERE resolution=3600 AND bucket<?", hourCut},
		{"DELETE FROM monitoring_ap_clients WHERE last_at<?", hourCut},
	} {
		// ignored: Only the SQL error is consumed.
		if _, err := tx.ExecContext(ctx, stmt.sql, stmt.cut); err != nil {
			return err
		}
	}
	// Quota pruning never fails collection (Claude condition a.2).
	// ignored: Best-effort quota trim; errors are absorbed so collection never aborts.
	_ = trimMonitoringSeriesQuota(ctx, tx, at)
	return nil
}

func compactDeviceBuckets(ctx context.Context, tx *sql.Tx, fromRes, toRes, cutoff int64) error {
	const q = `INSERT INTO monitoring_device_buckets (
 device_id, resolution, bucket, gap, drop_seen,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n,
 cpu_min_x10, cpu_sum_x10, cpu_max_x10, cpu_n,
 mem_min_x10, mem_sum_x10, mem_max_x10, mem_n,
 temp_min_x10, temp_sum_x10, temp_max_x10, temp_n,
 volt_min_x10, volt_sum_x10, volt_max_x10, volt_n,
 ping_min_x10, ping_sum_x10, ping_max_x10, ping_probes, ping_replies, ping_rtt_n,
 sig_min_x10, sig_sum_x10, sig_max_x10, sig_n,
 noise_min_x10, noise_sum_x10, noise_max_x10, noise_n,
 ccq_min_x10, ccq_sum_x10, ccq_max_x10, ccq_n,
 ap_tp_min_kbps, ap_tp_sum_kbps, ap_tp_max_kbps, ap_tp_n,
 ap_cap_min_kbps, ap_cap_sum_kbps, ap_cap_max_kbps, ap_cap_n
)
SELECT
 device_id, ?, (bucket/?)*?, max(gap), max(drop_seen),
 min(sessions_min), sum(sessions_sum), max(sessions_max), max(sessions_last), sum(sessions_n),
 min(cpu_min_x10), sum(cpu_sum_x10), max(cpu_max_x10), sum(cpu_n),
 min(mem_min_x10), sum(mem_sum_x10), max(mem_max_x10), sum(mem_n),
 min(temp_min_x10), sum(temp_sum_x10), max(temp_max_x10), sum(temp_n),
 min(volt_min_x10), sum(volt_sum_x10), max(volt_max_x10), sum(volt_n),
 min(ping_min_x10), sum(ping_sum_x10), max(ping_max_x10), sum(ping_probes), sum(ping_replies), sum(ping_rtt_n),
 min(sig_min_x10), sum(sig_sum_x10), max(sig_max_x10), sum(sig_n),
 min(noise_min_x10), sum(noise_sum_x10), max(noise_max_x10), sum(noise_n),
 min(ccq_min_x10), sum(ccq_sum_x10), max(ccq_max_x10), sum(ccq_n),
 min(ap_tp_min_kbps), sum(ap_tp_sum_kbps), max(ap_tp_max_kbps), sum(ap_tp_n),
 min(ap_cap_min_kbps), sum(ap_cap_sum_kbps), max(ap_cap_max_kbps), sum(ap_cap_n)
FROM monitoring_device_buckets
WHERE resolution=? AND bucket<?
GROUP BY device_id, bucket/?
ON CONFLICT(device_id, resolution, bucket) DO UPDATE SET
 gap=max(gap, excluded.gap), drop_seen=max(drop_seen, excluded.drop_seen),
 sessions_min=min(COALESCE(sessions_min, excluded.sessions_min), COALESCE(excluded.sessions_min, sessions_min)),
 sessions_sum=COALESCE(sessions_sum,0)+COALESCE(excluded.sessions_sum,0),
 sessions_max=max(COALESCE(sessions_max, excluded.sessions_max), COALESCE(excluded.sessions_max, sessions_max)),
 sessions_last=COALESCE(excluded.sessions_last, sessions_last),
 sessions_n=sessions_n+excluded.sessions_n,
 cpu_min_x10=min(COALESCE(cpu_min_x10, excluded.cpu_min_x10), COALESCE(excluded.cpu_min_x10, cpu_min_x10)),
 cpu_sum_x10=COALESCE(cpu_sum_x10,0)+COALESCE(excluded.cpu_sum_x10,0),
 cpu_max_x10=max(COALESCE(cpu_max_x10, excluded.cpu_max_x10), COALESCE(excluded.cpu_max_x10, cpu_max_x10)),
 cpu_n=cpu_n+excluded.cpu_n,
 mem_min_x10=min(COALESCE(mem_min_x10, excluded.mem_min_x10), COALESCE(excluded.mem_min_x10, mem_min_x10)),
 mem_sum_x10=COALESCE(mem_sum_x10,0)+COALESCE(excluded.mem_sum_x10,0),
 mem_max_x10=max(COALESCE(mem_max_x10, excluded.mem_max_x10), COALESCE(excluded.mem_max_x10, mem_max_x10)),
 mem_n=mem_n+excluded.mem_n,
 temp_min_x10=min(COALESCE(temp_min_x10, excluded.temp_min_x10), COALESCE(excluded.temp_min_x10, temp_min_x10)),
 temp_sum_x10=COALESCE(temp_sum_x10,0)+COALESCE(excluded.temp_sum_x10,0),
 temp_max_x10=max(COALESCE(temp_max_x10, excluded.temp_max_x10), COALESCE(excluded.temp_max_x10, temp_max_x10)),
 temp_n=temp_n+excluded.temp_n,
 volt_min_x10=min(COALESCE(volt_min_x10, excluded.volt_min_x10), COALESCE(excluded.volt_min_x10, volt_min_x10)),
 volt_sum_x10=COALESCE(volt_sum_x10,0)+COALESCE(excluded.volt_sum_x10,0),
 volt_max_x10=max(COALESCE(volt_max_x10, excluded.volt_max_x10), COALESCE(excluded.volt_max_x10, volt_max_x10)),
 volt_n=volt_n+excluded.volt_n,
 ping_min_x10=min(COALESCE(ping_min_x10, excluded.ping_min_x10), COALESCE(excluded.ping_min_x10, ping_min_x10)),
 ping_sum_x10=COALESCE(ping_sum_x10,0)+COALESCE(excluded.ping_sum_x10,0),
 ping_max_x10=max(COALESCE(ping_max_x10, excluded.ping_max_x10), COALESCE(excluded.ping_max_x10, ping_max_x10)),
 ping_probes=ping_probes+excluded.ping_probes, ping_replies=ping_replies+excluded.ping_replies,
 ping_rtt_n=ping_rtt_n+excluded.ping_rtt_n,
 sig_min_x10=min(COALESCE(sig_min_x10, excluded.sig_min_x10), COALESCE(excluded.sig_min_x10, sig_min_x10)),
 sig_sum_x10=COALESCE(sig_sum_x10,0)+COALESCE(excluded.sig_sum_x10,0),
 sig_max_x10=max(COALESCE(sig_max_x10, excluded.sig_max_x10), COALESCE(excluded.sig_max_x10, sig_max_x10)),
 sig_n=sig_n+excluded.sig_n,
 noise_min_x10=min(COALESCE(noise_min_x10, excluded.noise_min_x10), COALESCE(excluded.noise_min_x10, noise_min_x10)),
 noise_sum_x10=COALESCE(noise_sum_x10,0)+COALESCE(excluded.noise_sum_x10,0),
 noise_max_x10=max(COALESCE(noise_max_x10, excluded.noise_max_x10), COALESCE(excluded.noise_max_x10, noise_max_x10)),
 noise_n=noise_n+excluded.noise_n,
 ccq_min_x10=min(COALESCE(ccq_min_x10, excluded.ccq_min_x10), COALESCE(excluded.ccq_min_x10, ccq_min_x10)),
 ccq_sum_x10=COALESCE(ccq_sum_x10,0)+COALESCE(excluded.ccq_sum_x10,0),
 ccq_max_x10=max(COALESCE(ccq_max_x10, excluded.ccq_max_x10), COALESCE(excluded.ccq_max_x10, ccq_max_x10)),
 ccq_n=ccq_n+excluded.ccq_n,
 ap_tp_min_kbps=min(COALESCE(ap_tp_min_kbps, excluded.ap_tp_min_kbps), COALESCE(excluded.ap_tp_min_kbps, ap_tp_min_kbps)),
 ap_tp_sum_kbps=COALESCE(ap_tp_sum_kbps,0)+COALESCE(excluded.ap_tp_sum_kbps,0),
 ap_tp_max_kbps=max(COALESCE(ap_tp_max_kbps, excluded.ap_tp_max_kbps), COALESCE(excluded.ap_tp_max_kbps, ap_tp_max_kbps)),
 ap_tp_n=ap_tp_n+excluded.ap_tp_n,
 ap_cap_min_kbps=min(COALESCE(ap_cap_min_kbps, excluded.ap_cap_min_kbps), COALESCE(excluded.ap_cap_min_kbps, ap_cap_min_kbps)),
 ap_cap_sum_kbps=COALESCE(ap_cap_sum_kbps,0)+COALESCE(excluded.ap_cap_sum_kbps,0),
 ap_cap_max_kbps=max(COALESCE(ap_cap_max_kbps, excluded.ap_cap_max_kbps), COALESCE(excluded.ap_cap_max_kbps, ap_cap_max_kbps)),
 ap_cap_n=ap_cap_n+excluded.ap_cap_n`
	// ignored: Only the SQL error is consumed.
	_, err := tx.ExecContext(ctx, q, toRes, toRes, toRes, fromRes, cutoff, toRes)
	return err
}

func compactInterfaceBuckets(ctx context.Context, tx *sql.Tx, fromRes, toRes, cutoff int64) error {
	const q = `INSERT INTO monitoring_interface_buckets (
 iface_id, resolution, bucket,
 rx_min_kbps, rx_sum_kbps, rx_max_kbps, rx_last_kbps,
 tx_min_kbps, tx_sum_kbps, tx_max_kbps, tx_last_kbps,
 samples, rx_errors, tx_errors, gap
)
SELECT
 iface_id, ?, (bucket/?)*?,
 min(rx_min_kbps), sum(rx_sum_kbps), max(rx_max_kbps), max(rx_last_kbps),
 min(tx_min_kbps), sum(tx_sum_kbps), max(tx_max_kbps), max(tx_last_kbps),
 sum(samples), sum(rx_errors), sum(tx_errors), max(gap)
FROM monitoring_interface_buckets
WHERE resolution=? AND bucket<?
GROUP BY iface_id, bucket/?
ON CONFLICT(iface_id, resolution, bucket) DO UPDATE SET
 rx_min_kbps=min(COALESCE(rx_min_kbps, excluded.rx_min_kbps), COALESCE(excluded.rx_min_kbps, rx_min_kbps)),
 rx_sum_kbps=COALESCE(rx_sum_kbps,0)+COALESCE(excluded.rx_sum_kbps,0),
 rx_max_kbps=max(COALESCE(rx_max_kbps, excluded.rx_max_kbps), COALESCE(excluded.rx_max_kbps, rx_max_kbps)),
 rx_last_kbps=COALESCE(excluded.rx_last_kbps, rx_last_kbps),
 tx_min_kbps=min(COALESCE(tx_min_kbps, excluded.tx_min_kbps), COALESCE(excluded.tx_min_kbps, tx_min_kbps)),
 tx_sum_kbps=COALESCE(tx_sum_kbps,0)+COALESCE(excluded.tx_sum_kbps,0),
 tx_max_kbps=max(COALESCE(tx_max_kbps, excluded.tx_max_kbps), COALESCE(excluded.tx_max_kbps, tx_max_kbps)),
 tx_last_kbps=COALESCE(excluded.tx_last_kbps, tx_last_kbps),
 samples=samples+excluded.samples,
 rx_errors=rx_errors+excluded.rx_errors,
 tx_errors=tx_errors+excluded.tx_errors,
 gap=max(gap, excluded.gap)`
	// ignored: Only the SQL error is consumed.
	_, err := tx.ExecContext(ctx, q, toRes, toRes, toRes, fromRes, cutoff, toRes)
	return err
}

func trimMonitoringSeriesQuota(ctx context.Context, tx *sql.Tx, at time.Time) error {
	var devRows, ifRows int64
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM monitoring_device_buckets").Scan(&devRows); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM monitoring_interface_buckets").Scan(&ifRows); err != nil {
		return err
	}
	used := devRows*estDeviceBucketBytes + ifRows*estIfaceBucketBytes
	if used <= monitoringSeriesBytesLimit {
		return nil
	}
	target := (monitoringSeriesBytesLimit * 9) / 10
	excess := used - target
	removed := int64(0)
	if ifRows > 0 && excess > 0 {
		n := min(ifRows, (excess/estIfaceBucketBytes)+1)
		res, err := tx.ExecContext(ctx,
			`DELETE FROM monitoring_interface_buckets WHERE (iface_id, resolution, bucket) IN (
			 SELECT iface_id, resolution, bucket FROM monitoring_interface_buckets ORDER BY bucket ASC LIMIT ?
			)`, n)
		if err == nil {
			// ignored: RowsAffected on SQLite DELETE is always valid.
			k, _ := res.RowsAffected()
			removed += k
			excess -= k * estIfaceBucketBytes
		}
	}
	if devRows > 0 && excess > 0 {
		n := min(devRows, (excess/estDeviceBucketBytes)+1)
		res, err := tx.ExecContext(ctx,
			`DELETE FROM monitoring_device_buckets WHERE (device_id, resolution, bucket) IN (
			 SELECT device_id, resolution, bucket FROM monitoring_device_buckets ORDER BY bucket ASC LIMIT ?
			)`, n)
		if err == nil {
			// ignored: RowsAffected on SQLite DELETE is always valid.
			k, _ := res.RowsAffected()
			removed += k
		}
	}
	if removed == 0 {
		return nil
	}
	var oldest sql.NullInt64
	// ignored: Empty table leaves oldest invalid.
	_ = tx.QueryRowContext(ctx, "SELECT min(bucket) FROM monitoring_device_buckets").Scan(&oldest)
	// ignored: Best-effort limit tracking.
	_, _ = tx.ExecContext(ctx,
		`INSERT INTO monitoring_series_limits(singleton, pruned_at, pruned_rows, oldest_kept) VALUES(1,?,?,?)
		 ON CONFLICT(singleton) DO UPDATE SET pruned_at=excluded.pruned_at,
		 pruned_rows=pruned_rows+excluded.pruned_rows, oldest_kept=excluded.oldest_kept`,
		at.Unix(), removed, oldest.Int64,
	)
	recordStorageLimitEvent(ctx, tx, at, removed)
	return nil
}

func recordStorageLimitEvent(ctx context.Context, tx *sql.Tx, at time.Time, removed int64) {
	stamp := equipment.PPTime(at.UTC().Truncate(24 * time.Hour))
	key := "storage_limit:" + stamp
	// ignored: The quota receipt is best-effort and aggregates pruning across the day.
	_, _ = tx.ExecContext(ctx, `
		INSERT INTO event_records(event_id,type,legacy_kind,severity,severity_reason,
		 subject_kind,subject,started_at,last_seen_at,ended_at,state,after_json,source,source_key)
		VALUES(?,'storage.limit','STORAGE_LIMIT','medium','Impacto operacional',
		 'resource','limite de armazenamento',?,?,?,'point',json_quote(?),'collector',?)
		ON CONFLICT(source_key) DO UPDATE SET after_json=excluded.after_json,
		 last_seen_at=excluded.last_seen_at, count=event_records.count+1,revision=event_records.revision+1`,
		key, stamp, equipment.PPTime(at), stamp, fmt.Sprintf("%d pontos antigos removidos", removed), key)
}

func computeInterfaceDeltas(
	r monitoring.InterfaceSample, prev prevInterfaceCounters, nowSec, uptimeNS int64,
) ifaceDeltaResult {
	dt := nowSec - prev.lastAt
	if dt <= 0 || dt > 300 || (uptimeNS > 0 && prev.lastUp > 0 && uptimeNS < prev.lastUp) {
		return ifaceDeltaResult{}
	}
	if r.RxBytes == nil || r.TxBytes == nil || !prev.rx.Valid || !prev.tx.Valid {
		return ifaceDeltaResult{}
	}
	dRx, dTx := int64(*r.RxBytes)-prev.rx.Int64, int64(*r.TxBytes)-prev.tx.Int64
	if dRx < 0 || dTx < 0 {
		return ifaceDeltaResult{}
	}
	return ifaceDeltaResult{
		rxKbps: (dRx * 8) / (dt * 1000),
		txKbps: (dTx * 8) / (dt * 1000),
		dRxErr: nonNegDelta(r.RxErrors, prev.rxErr),
		dTxErr: nonNegDelta(r.TxErrors, prev.txErr),
		ok:     true,
	}
}

func nonNegDelta(cur *uint64, prev sql.NullInt64) int64 {
	if cur == nil || !prev.Valid || int64(*cur) < prev.Int64 {
		return 0
	}
	return int64(*cur) - prev.Int64
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullInt64(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

func ptrCount(v *int64) int {
	if v == nil {
		return 0
	}
	return 1
}

func nullBoolPtr(v *bool) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(boolToInt(*v)), Valid: true}
}

func nullUintPtr(v *uint64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*v), Valid: true}
}
