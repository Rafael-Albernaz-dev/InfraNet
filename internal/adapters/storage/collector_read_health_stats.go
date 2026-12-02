package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/pulse"
)

const (
	sampleRollupBucketSec  = 900
	attemptRollupBucketSec = 3600
)

type deviceSampleStat struct {
	pingFound, pingOK     int64
	metricFound, metricOK int64
	inPingCohort          bool
	inMetricCohort        bool
}

type sampleWindowSpec struct {
	kind                  string
	cadence, start24, end int64
}

type sampleScanRange struct {
	kind       string
	fromBucket int64
	toBucket   int64
	isPing     bool
}

func loadDeviceSampleStats(
	ctx context.Context,
	db *sql.DB,
	start24, end int64,
) (map[string]*deviceSampleStat, pulse.CoverageWindow, pulse.CoverageWindow, error) {
	out := map[string]*deviceSampleStat{}
	ensure := func(id string) *deviceSampleStat {
		st, ok := out[id]
		if !ok {
			st = &deviceSampleStat{}
			out[id] = st
		}
		return st
	}
	pingCov, err := scanKindSampleStats(ctx, db, sampleWindowSpec{"ping", 10, start24, end}, out, ensure)
	if err != nil {
		return nil, pulse.CoverageWindow{}, pulse.CoverageWindow{}, err
	}
	metricCov, err := scanKindSampleStats(ctx, db, sampleWindowSpec{"metric", 60, start24, end}, out, ensure)
	if err != nil {
		return nil, pulse.CoverageWindow{}, pulse.CoverageWindow{}, err
	}
	return out, pingCov, metricCov, nil
}

func scanKindSampleStats(
	ctx context.Context,
	db *sql.DB,
	spec sampleWindowSpec,
	stats map[string]*deviceSampleStat,
	ensure func(string) *deviceSampleStat,
) (pulse.CoverageWindow, error) {
	first, after, slots := pulse.SampleCoverageSlots(spec.start24, spec.end, spec.cadence)
	if slots <= 0 {
		return pulse.CoverageWindow{}, nil
	}
	isPing := spec.kind == "ping"
	cohortRange := sampleScanRange{kind: spec.kind, fromBucket: first - 120, toBucket: first + 120, isPing: isPing}
	if err := scanSampleCohort(ctx, db, cohortRange, ensure); err != nil {
		return pulse.CoverageWindow{}, err
	}
	firstFull := ((first + sampleRollupBucketSec - 1) / sampleRollupBucketSec) * sampleRollupBucketSec
	lastFull := (after / sampleRollupBucketSec) * sampleRollupBucketSec
	if firstFull < lastFull {
		fullRange := sampleScanRange{kind: spec.kind, fromBucket: firstFull, toBucket: lastFull, isPing: isPing}
		if err := addSampleBucketStats(ctx, db, fullRange, ensure); err != nil {
			return pulse.CoverageWindow{}, err
		}
		if first < firstFull {
			left := sampleScanRange{kind: spec.kind, fromBucket: first, toBucket: firstFull, isPing: isPing}
			if err := addRawSampleStats(ctx, db, left, ensure); err != nil {
				return pulse.CoverageWindow{}, err
			}
		}
		if lastFull < after {
			right := sampleScanRange{kind: spec.kind, fromBucket: lastFull, toBucket: after, isPing: isPing}
			if err := addRawSampleStats(ctx, db, right, ensure); err != nil {
				return pulse.CoverageWindow{}, err
			}
		}
	} else {
		all := sampleScanRange{kind: spec.kind, fromBucket: first, toBucket: after, isPing: isPing}
		if err := addRawSampleStats(ctx, db, all, ensure); err != nil {
			return pulse.CoverageWindow{}, err
		}
	}
	return summarizeKindCoverage(stats, slots, isPing), nil
}

func scanSampleCohort(
	ctx context.Context,
	db *sql.DB,
	r sampleScanRange,
	ensure func(string) *deviceSampleStat,
) error {
	// Unary +kind forces SQLite to seek via collector_samples_retention(at_bucket).
	const query = `
		SELECT DISTINCT device_id
		FROM collector_samples
		WHERE +kind=? AND at_bucket BETWEEN ? AND ?`
	rows, err := db.QueryContext(ctx, query, r.kind, r.fromBucket, r.toBucket)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		st := ensure(id)
		if r.isPing {
			st.inPingCohort = true
		} else {
			st.inMetricCohort = true
		}
	}
	return rows.Err()
}

func addSampleBucketStats(
	ctx context.Context,
	db *sql.DB,
	r sampleScanRange,
	ensure func(string) *deviceSampleStat,
) error {
	const query = `
		SELECT device_id, SUM(found), SUM(successes)
		FROM collector_sample_buckets
		WHERE kind=? AND bucket>=? AND bucket<?
		GROUP BY device_id`
	return scanSampleCountRows(ctx, db, query, []any{r.kind, r.fromBucket, r.toBucket}, r.isPing, ensure)
}

func addRawSampleStats(
	ctx context.Context,
	db *sql.DB,
	r sampleScanRange,
	ensure func(string) *deviceSampleStat,
) error {
	// Unary +kind forces SQLite to seek via collector_samples_retention(at_bucket).
	const query = `
		SELECT device_id, COUNT(*), COALESCE(SUM(success),0)
		FROM collector_samples
		WHERE +kind=? AND at_bucket>=? AND at_bucket<?
		GROUP BY device_id`
	return scanSampleCountRows(ctx, db, query, []any{r.kind, r.fromBucket, r.toBucket}, r.isPing, ensure)
}

func scanSampleCountRows(
	ctx context.Context,
	db *sql.DB,
	query string,
	args []any,
	isPing bool,
	ensure func(string) *deviceSampleStat,
) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var found, okCount int64
		if err = rows.Scan(&id, &found, &okCount); err != nil {
			return err
		}
		st := ensure(id)
		if isPing {
			st.pingFound += found
			st.pingOK += okCount
		} else {
			st.metricFound += found
			st.metricOK += okCount
		}
	}
	return rows.Err()
}

func summarizeKindCoverage(stats map[string]*deviceSampleStat, slots int64, isPing bool) pulse.CoverageWindow {
	var devices, found, successes int64
	for _, st := range stats {
		if isPing {
			if st.inPingCohort {
				devices++
				found += st.pingFound
				successes += st.pingOK
			}
		} else if st.inMetricCohort {
			devices++
			found += st.metricFound
			successes += st.metricOK
		}
	}
	expected := slots * devices
	return pulse.CoverageWindow{
		Expected:  expected,
		Found:     found,
		Successes: successes,
		Gaps:      max(int64(0), expected-found),
	}
}

type deviceAttemptStat struct {
	slowestMS  int64
	err24Fault string
	err24Count int
}

type faultAgg struct {
	count  int
	lastAt int64
}

func loadDeviceAttemptStats(ctx context.Context, db *sql.DB, start24 int64) (map[string]*deviceAttemptStat, error) {
	out := map[string]*deviceAttemptStat{}
	ensure := func(id string) *deviceAttemptStat {
		st, ok := out[id]
		if !ok {
			st = &deviceAttemptStat{}
			out[id] = st
		}
		return st
	}
	firstFullHour := ((start24 + attemptRollupBucketSec - 1) / attemptRollupBucketSec) * attemptRollupBucketSec
	const hourlySlowQ = "SELECT device_id, MAX(max_duration_ms) FROM collector_read_attempt_hourly WHERE hour_bucket>=? GROUP BY device_id"
	if err := mergeSlowest(ctx, db, hourlySlowQ, []any{firstFullHour}, ensure); err != nil {
		return nil, err
	}
	if start24 < firstFullHour {
		const rawSlowQ = "SELECT device_id, MAX(duration_ms) FROM collector_read_attempts WHERE at_unix>=? AND at_unix<? GROUP BY device_id"
		if err := mergeSlowest(ctx, db, rawSlowQ, []any{start24, firstFullHour}, ensure); err != nil {
			return nil, err
		}
	}
	faults := map[string]map[string]faultAgg{}
	const hourlyFaultQ = `SELECT device_id, fault, SUM(fail_count), MAX(last_at_unix)
		FROM collector_read_fault_hourly WHERE hour_bucket>=? GROUP BY device_id, fault`
	if err := mergeFaults(ctx, db, hourlyFaultQ, []any{firstFullHour}, faults); err != nil {
		return nil, err
	}
	if start24 < firstFullHour {
		const rawFaultQ = `SELECT device_id, fault, COUNT(*), MAX(at_unix)
			FROM collector_read_attempts WHERE at_unix>=? AND at_unix<? AND success=0 AND fault<>'' GROUP BY device_id, fault`
		if err := mergeFaults(ctx, db, rawFaultQ, []any{start24, firstFullHour}, faults); err != nil {
			return nil, err
		}
	}
	applyTopFaults(faults, ensure)
	return out, nil
}

func applyTopFaults(faults map[string]map[string]faultAgg, ensure func(string) *deviceAttemptStat) {
	for id, byFault := range faults {
		var bestFault string
		var best faultAgg
		for fault, agg := range byFault {
			if agg.count > best.count || (agg.count == best.count && agg.lastAt > best.lastAt) {
				bestFault, best = fault, agg
			}
		}
		if best.count > 0 {
			st := ensure(id)
			st.err24Fault, st.err24Count = bestFault, best.count
		}
	}
}

func mergeSlowest(ctx context.Context, db *sql.DB, query string, args []any, ensure func(string) *deviceAttemptStat) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var ms int64
		if err = rows.Scan(&id, &ms); err != nil {
			return err
		}
		st := ensure(id)
		if ms > st.slowestMS {
			st.slowestMS = ms
		}
	}
	return rows.Err()
}

func mergeFaults(ctx context.Context, db *sql.DB, query string, args []any, faults map[string]map[string]faultAgg) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, fault string
		var cnt int
		var lastAt int64
		if err = rows.Scan(&id, &fault, &cnt, &lastAt); err != nil {
			return err
		}
		byFault := faults[id]
		if byFault == nil {
			byFault = map[string]faultAgg{}
			faults[id] = byFault
		}
		cur := byFault[fault]
		cur.count += cnt
		if lastAt > cur.lastAt {
			cur.lastAt = lastAt
		}
		byFault[fault] = cur
	}
	return rows.Err()
}
