package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"infradesktop/internal/modules/equipment"
)

const measurementWindow = 5 * time.Minute

func (r *detectorRound) networkGap(ctx context.Context, tx *sql.Tx, from time.Time) (bool, error) {
	var gap bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM network_events WHERE kind='NO_NETWORK'
		AND started_at<=? AND (ended_at='' OR ended_at>?))`,
		equipment.PPTime(r.now), equipment.PPTime(from)).Scan(&gap)
	return gap, err
}

type detectorMetrics struct {
	device                                             string
	firstPing, lastPing, probes, replies, rttN, rttSum int64
	firstCPU, lastCPU, cpuMin, cpuMax, cpuN            int64
}

const detectorMetricsQuery = `SELECT d.id,
	COALESCE(MIN(bucket) FILTER(WHERE ping_probes>0),0),COALESCE(MAX(bucket) FILTER(WHERE ping_probes>0),0),
	SUM(ping_probes),SUM(ping_replies),SUM(ping_rtt_n),COALESCE(SUM(ping_sum_x10),0),
	COALESCE(MIN(bucket) FILTER(WHERE cpu_n>0),0),COALESCE(MAX(bucket) FILTER(WHERE cpu_n>0),0),
	COALESCE(MIN(cpu_min_x10),0),COALESCE(MAX(cpu_max_x10),0),SUM(cpu_n)
	FROM devices d CROSS JOIN monitoring_device_buckets b
	WHERE b.device_id=d.id AND resolution=10 AND bucket BETWEEN ? AND ? AND gap=0
	AND (ping_probes>0 OR cpu_n>0) GROUP BY d.id`

func (r *detectorRound) loadMetrics(ctx context.Context, tx *sql.Tx) error {
	start := bucketFloor(r.now.Add(-measurementWindow), 10) + 10
	end := bucketFloor(r.now, 10)
	gap, err := r.networkGap(ctx, tx, r.now.Add(-measurementWindow))
	if err != nil {
		return err
	}
	return detectorRows(ctx, tx, detectorMetricsQuery, []any{start, end}, func(rows *sql.Rows) error {
		var v detectorMetrics
		if err := rows.Scan(&v.device, &v.firstPing, &v.lastPing, &v.probes, &v.replies, &v.rttN,
			&v.rttSum, &v.firstCPU, &v.lastCPU, &v.cpuMin, &v.cpuMax, &v.cpuN); err != nil {
			return err
		}
		if !gap && v.lastPing >= end-10 {
			r.evaluatePing(v)
		}
		if v.cpuN >= 4 && v.firstCPU <= start+10 && v.lastCPU >= end-30 &&
			(r.metricOpen(highCPU, v.device) || v.cpuMin > 900) {
			r.addMetric(highCPU, v.device, detectorMetricWindow{v.firstCPU, v.lastCPU, int(v.cpuN)},
				v.cpuMin > 900, v.cpuMax < 800, fmt.Sprintf("CPU entre %.1f%% e %.1f%% em %d amostras.",
					float64(v.cpuMin)/10, float64(v.cpuMax)/10, v.cpuN))
		}
		return nil
	})
}

func (r *detectorRound) evaluatePing(v detectorMetrics) {
	if v.rttN >= 10 && (r.metricOpen(highLatency, v.device) || v.rttSum > 1500*v.rttN) {
		r.addMetric(highLatency, v.device, detectorMetricWindow{v.firstPing, v.lastPing, int(v.rttN)},
			v.rttSum > 1500*v.rttN, v.rttSum < 1200*v.rttN,
			fmt.Sprintf("Latência média de %.1f ms em %d respostas.", float64(v.rttSum)/float64(v.rttN)/10, v.rttN))
	}
	if v.probes >= 10 && v.replies > 0 && v.replies <= v.probes {
		lost := v.probes - v.replies
		if lost*5 <= v.probes && !r.metricOpen(packetLoss, v.device) {
			return
		}
		r.addMetric(packetLoss, v.device, detectorMetricWindow{v.firstPing, v.lastPing, int(v.probes)},
			lost*5 > v.probes, lost*10 < v.probes,
			fmt.Sprintf("%d de %d pacotes sem resposta.", lost, v.probes))
	}
}

func (r *detectorRound) metricOpen(rule detectorRule, device string) bool {
	// ignored: Only the presence of an episode matters before assembling evidence.
	_, open := r.open[detectorKey{kind: rule.kind, device: device}]
	return open
}

type detectorMetricWindow struct {
	first, last int64
	count       int
}

func (r *detectorRound) addMetric(rule detectorRule, device string, window detectorMetricWindow, raise, clear bool, summary string) {
	at := time.Unix(window.last, 0).UTC()
	r.add(detectorSignal{rule: rule, device: device, first: time.Unix(window.first, 0).UTC(), last: at, count: window.count,
		raise: raise, clear: clear, proof: []detectorProof{{at, summary}}})
}
