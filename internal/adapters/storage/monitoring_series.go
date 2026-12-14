package storage

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

type HealthSample struct {
	CPUX10  *int64
	MemX10  *int64
	TempX10 *int64
	VoltX10 *int64
}

type APRadioSample struct {
	Clients   int
	SigX10    *int64
	NoiseX10  *int64
	CCQX10    *int64
	TpKbps    *int64
	CapKbps   *int64
	APClients []APClientState
}

type APClientState struct {
	IfaceName  string
	MAC        string
	UptimeSec  int64
	TxBytes    *int64
	RxBytes    *int64
	TxModKbps  *int64
	RxModKbps  *int64
	SignalX10  *int64
	CCQX10     *int64
	AirtimeX10 *int64
}

type sessionBucketWrite struct {
	deviceID   string
	resolution int64
	bucket     int64
	online     int
	gap        bool
	drop       bool
}

type prevInterfaceCounters struct {
	rx, tx, rxErr, txErr sql.NullInt64
	lastAt, lastUp       int64
}

type ifaceDeltaResult struct {
	rxKbps, txKbps int64
	dRxErr, dTxErr int64
	ok             bool
}

func healthSampleFromDeviceHealth(h *equipment.DeviceHealth) HealthSample {
	if h == nil {
		return HealthSample{}
	}
	var s HealthSample
	if h.CPU != nil {
		v := int64(*h.CPU) * 10
		s.CPUX10 = &v
	}
	if h.FreeMemory != nil && h.TotalMemory != nil && *h.TotalMemory > 0 && *h.FreeMemory <= *h.TotalMemory {
		used := *h.TotalMemory - *h.FreeMemory
		pct := (float64(used) * 100.0) / float64(*h.TotalMemory)
		v := int64(math.Round(pct * 10))
		s.MemX10 = &v
	}
	if h.Temperature != nil {
		v := int64(math.Round(*h.Temperature * 10))
		s.TempX10 = &v
	}
	if h.Voltage != nil {
		v := int64(math.Round(*h.Voltage * 10))
		s.VoltX10 = &v
	}
	return s
}

func bucketFloor(at time.Time, resolution int64) int64 {
	return (at.Unix() / resolution) * resolution
}

func upsertSessionBucket(ctx context.Context, tx *sql.Tx, w sessionBucketWrite) error {
	gapInt, dropInt := boolToInt(w.gap), boolToInt(w.drop)
	const q = `INSERT INTO monitoring_device_buckets (
 device_id, resolution, bucket, gap, drop_seen,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n
) VALUES (?,?,?,?,?,?,?,?,?,1)
ON CONFLICT(device_id, resolution, bucket) DO UPDATE SET
 gap=max(gap, excluded.gap),
 drop_seen=max(drop_seen, excluded.drop_seen),
 sessions_min=CASE WHEN sessions_min IS NULL THEN excluded.sessions_min
  ELSE min(sessions_min, excluded.sessions_min) END,
 sessions_sum=COALESCE(sessions_sum,0)+excluded.sessions_sum,
 sessions_max=CASE WHEN sessions_max IS NULL THEN excluded.sessions_max
  ELSE max(sessions_max, excluded.sessions_max) END,
 sessions_last=excluded.sessions_last,
 sessions_n=sessions_n+1`
	// ignored: Only the SQL error is consumed; row count is not needed for upsert.
	_, err := tx.ExecContext(ctx, q, w.deviceID, w.resolution, w.bucket, gapInt, dropInt,
		w.online, w.online, w.online, w.online)
	return err
}

func upsertHealthBucket(
	ctx context.Context, tx collectionQueries, deviceID string, resolution, bucket int64, s HealthSample,
) error {
	if s.CPUX10 == nil && s.MemX10 == nil && s.TempX10 == nil && s.VoltX10 == nil {
		return nil
	}
	const q = `INSERT INTO monitoring_device_buckets (
 device_id, resolution, bucket,
 cpu_min_x10, cpu_sum_x10, cpu_max_x10, cpu_n,
 mem_min_x10, mem_sum_x10, mem_max_x10, mem_n,
 temp_min_x10, temp_sum_x10, temp_max_x10, temp_n,
 volt_min_x10, volt_sum_x10, volt_max_x10, volt_n
) VALUES (?,?,?, ?,?,?,?, ?,?,?,?, ?,?,?,?, ?,?,?,?)
ON CONFLICT(device_id, resolution, bucket) DO UPDATE SET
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
 volt_n=volt_n+excluded.volt_n`
	// ignored: Only the SQL error is consumed; row count is not needed for upsert.
	_, err := tx.ExecContext(ctx, q, deviceID, resolution, bucket,
		nullInt64(s.CPUX10), nullInt64(s.CPUX10), nullInt64(s.CPUX10), ptrCount(s.CPUX10),
		nullInt64(s.MemX10), nullInt64(s.MemX10), nullInt64(s.MemX10), ptrCount(s.MemX10),
		nullInt64(s.TempX10), nullInt64(s.TempX10), nullInt64(s.TempX10), ptrCount(s.TempX10),
		nullInt64(s.VoltX10), nullInt64(s.VoltX10), nullInt64(s.VoltX10), ptrCount(s.VoltX10),
	)
	return err
}

func detectHealthSpikeEvent(
	ctx context.Context, tx collectionQueries, deviceID string, at time.Time, s HealthSample,
) error {
	if s.VoltX10 == nil && s.CPUX10 == nil {
		return nil
	}
	prevBucket := bucketFloor(at, 60) - 60
	var prevCPU, prevVolt sql.NullInt64
	err := tx.QueryRowContext(ctx,
		`SELECT CASE WHEN cpu_n>0 THEN cpu_sum_x10/cpu_n END,
		 CASE WHEN volt_n>0 THEN volt_sum_x10/volt_n END
		 FROM monitoring_device_buckets WHERE device_id=? AND resolution=60 AND bucket=?`,
		deviceID, prevBucket,
	).Scan(&prevCPU, &prevVolt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	stamp := equipment.PPTime(at)
	if s.VoltX10 != nil && prevVolt.Valid && prevVolt.Int64-*s.VoltX10 >= 15 {
		before := fmt.Sprintf("%.1f V", float64(prevVolt.Int64)/10.0)
		after := fmt.Sprintf("%.1f V", float64(*s.VoltX10)/10.0)
		// ignored: Only the SQL error is consumed.
		if _, err = tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source)
			 VALUES(?,?,?,?,?,?,?)`,
			deviceID, "HEALTH_SPIKE", "tensão", stamp, before, after, "collector",
		); err != nil {
			return err
		}
	}
	if s.CPUX10 != nil && prevCPU.Valid && *s.CPUX10-prevCPU.Int64 >= 400 {
		before := fmt.Sprintf("%.0f %%", float64(prevCPU.Int64)/10.0)
		after := fmt.Sprintf("%.0f %%", float64(*s.CPUX10)/10.0)
		// ignored: Only the SQL error is consumed.
		_, err = tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO device_events(device_id,kind,subject,at,before_value,after_value,source)
			 VALUES(?,?,?,?,?,?,?)`,
			deviceID, "HEALTH_SPIKE", "CPU", stamp, before, after, "collector",
		)
		return err
	}
	return nil
}

func upsertPingBucket(
	ctx context.Context, tx *sql.Tx, deviceID string, at time.Time, rttMS *float64, replied bool,
) error {
	var rttX10 sql.NullInt64
	if replied && rttMS != nil && *rttMS > 0 {
		rttX10 = sql.NullInt64{Int64: max(1, int64(math.Round(*rttMS*10))), Valid: true}
	}
	repInt := boolToInt(replied)
	const q = `INSERT INTO monitoring_device_buckets (
 device_id, resolution, bucket,
 ping_min_x10, ping_sum_x10, ping_max_x10, ping_probes, ping_replies, ping_rtt_n
) VALUES (?,?,?,?,?,?,1,?,?)
ON CONFLICT(device_id, resolution, bucket) DO UPDATE SET
 ping_min_x10=min(COALESCE(ping_min_x10, excluded.ping_min_x10), COALESCE(excluded.ping_min_x10, ping_min_x10)),
 ping_sum_x10=COALESCE(ping_sum_x10,0)+COALESCE(excluded.ping_sum_x10,0),
 ping_max_x10=max(COALESCE(ping_max_x10, excluded.ping_max_x10), COALESCE(excluded.ping_max_x10, ping_max_x10)),
 ping_probes=ping_probes+1,
 ping_replies=ping_replies+excluded.ping_replies,
 ping_rtt_n=ping_rtt_n+excluded.ping_rtt_n`
	for _, res := range []int64{10, 60} {
		// ignored: Only the SQL error is consumed.
		if _, err := tx.ExecContext(ctx, q, deviceID, res, bucketFloor(at, res),
			rttX10, rttX10, rttX10, repInt, boolToInt(rttX10.Valid)); err != nil {
			return err
		}
	}
	return nil
}

func recordAPRadioBuckets(
	ctx context.Context, tx *sql.Tx, deviceID string, at time.Time, sample APRadioSample,
) error {
	b60 := bucketFloor(at, 60)
	const q = `INSERT INTO monitoring_device_buckets (
 device_id, resolution, bucket,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n,
 sig_min_x10, sig_sum_x10, sig_max_x10, sig_n,
 noise_min_x10, noise_sum_x10, noise_max_x10, noise_n,
 ccq_min_x10, ccq_sum_x10, ccq_max_x10, ccq_n,
 ap_tp_min_kbps, ap_tp_sum_kbps, ap_tp_max_kbps, ap_tp_n,
 ap_cap_min_kbps, ap_cap_sum_kbps, ap_cap_max_kbps, ap_cap_n
) VALUES (?,?,?, ?,?,?,?,?, ?,?,?,?, ?,?,?,?, ?,?,?,?, ?,?,?,?, ?,?,?,?)
ON CONFLICT(device_id, resolution, bucket) DO UPDATE SET
 sessions_min=min(COALESCE(sessions_min, excluded.sessions_min), COALESCE(excluded.sessions_min, sessions_min)),
 sessions_sum=COALESCE(sessions_sum,0)+excluded.sessions_sum,
 sessions_max=max(COALESCE(sessions_max, excluded.sessions_max), COALESCE(excluded.sessions_max, sessions_max)),
 sessions_last=excluded.sessions_last, sessions_n=sessions_n+1,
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
	if _, err := tx.ExecContext(ctx, q, deviceID, 60, b60,
		sample.Clients, sample.Clients, sample.Clients, sample.Clients, 1,
		nullInt64(sample.SigX10), nullInt64(sample.SigX10), nullInt64(sample.SigX10), ptrCount(sample.SigX10),
		nullInt64(sample.NoiseX10), nullInt64(sample.NoiseX10), nullInt64(sample.NoiseX10), ptrCount(sample.NoiseX10),
		nullInt64(sample.CCQX10), nullInt64(sample.CCQX10), nullInt64(sample.CCQX10), ptrCount(sample.CCQX10),
		nullInt64(sample.TpKbps), nullInt64(sample.TpKbps), nullInt64(sample.TpKbps), ptrCount(sample.TpKbps),
		nullInt64(sample.CapKbps), nullInt64(sample.CapKbps), nullInt64(sample.CapKbps), ptrCount(sample.CapKbps),
	); err != nil {
		return err
	}
	return upsertAPClientStates(ctx, tx, deviceID, at, sample.APClients)
}

func upsertAPClientStates(
	ctx context.Context, tx *sql.Tx, deviceID string, at time.Time, clients []APClientState,
) error {
	nowSec := at.Unix()
	cut24h := nowSec - 86400
	for _, c := range clients {
		if err := upsertSingleAPClient(ctx, tx, deviceID, c, nowSec, cut24h); err != nil {
			return err
		}
	}
	return nil
}

func upsertSingleAPClient(
	ctx context.Context, tx *sql.Tx, deviceID string, c APClientState, nowSec, cut24h int64,
) error {
	var prevAt, prevUp int64
	var prevTx, prevRx, prevPeak, prevPeakAt sql.NullInt64
	err := tx.QueryRowContext(ctx,
		`SELECT last_at, last_uptime_sec, last_tx_bytes, last_rx_bytes, peak_24h_kbps, peak_at
		 FROM monitoring_ap_clients WHERE device_id=? AND iface_name=? AND mac=?`,
		deviceID, c.IfaceName, c.MAC,
	).Scan(&prevAt, &prevUp, &prevTx, &prevRx, &prevPeak, &prevPeakAt)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	var rateKbps sql.NullInt64
	if err == nil && nowSec > prevAt && nowSec-prevAt <= 300 && c.UptimeSec >= prevUp &&
		c.TxBytes != nil && c.RxBytes != nil && prevTx.Valid && prevRx.Valid {
		dTx, dRx := *c.TxBytes-prevTx.Int64, *c.RxBytes-prevRx.Int64
		if dTx >= 0 && dRx >= 0 {
			rateKbps = sql.NullInt64{Int64: ((dTx + dRx) * 8) / ((nowSec - prevAt) * 1000), Valid: true}
		}
	}
	peak, peakAt := resolvePeak24h(prevPeak, prevPeakAt, rateKbps, nowSec, cut24h)
	// ignored: Only the SQL error is consumed.
	_, err = tx.ExecContext(ctx, `INSERT INTO monitoring_ap_clients (
 device_id, iface_name, mac, last_at, last_uptime_sec, last_tx_bytes, last_rx_bytes,
 rate_kbps, peak_24h_kbps, peak_at, tx_mod_kbps, rx_mod_kbps, signal_x10, ccq_x10, airtime_pct_x10
) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(device_id, iface_name, mac) DO UPDATE SET
 last_at=excluded.last_at, last_uptime_sec=excluded.last_uptime_sec,
 last_tx_bytes=excluded.last_tx_bytes, last_rx_bytes=excluded.last_rx_bytes,
 rate_kbps=excluded.rate_kbps, peak_24h_kbps=excluded.peak_24h_kbps, peak_at=excluded.peak_at,
 tx_mod_kbps=excluded.tx_mod_kbps, rx_mod_kbps=excluded.rx_mod_kbps,
 signal_x10=excluded.signal_x10, ccq_x10=excluded.ccq_x10, airtime_pct_x10=excluded.airtime_pct_x10`,
		deviceID, c.IfaceName, c.MAC, nowSec, c.UptimeSec,
		nullInt64(c.TxBytes), nullInt64(c.RxBytes), rateKbps, peak, peakAt,
		nullInt64(c.TxModKbps), nullInt64(c.RxModKbps),
		nullInt64(c.SignalX10), nullInt64(c.CCQX10), nullInt64(c.AirtimeX10),
	)
	return err
}

func resolvePeak24h(prevPeak, prevPeakAt, rate sql.NullInt64, nowSec, cut24h int64) (sql.NullInt64, int64) {
	if !rate.Valid {
		if prevPeak.Valid && prevPeakAt.Valid && prevPeakAt.Int64 >= cut24h {
			return prevPeak, prevPeakAt.Int64
		}
		return sql.NullInt64{}, 0
	}
	if !prevPeak.Valid || !prevPeakAt.Valid || prevPeakAt.Int64 < cut24h || rate.Int64 >= prevPeak.Int64 {
		return rate, nowSec
	}
	return prevPeak, prevPeakAt.Int64
}

func recordDeviceInterfaces(
	ctx context.Context, tx *sql.Tx, deviceID string, at time.Time,
	rows []monitoring.InterfaceSample, uptimeNS int64,
) (*int64, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	uplink := currentUplinkName(ctx, tx, deviceID)
	selected := monitoring.FilterStaticInterfaces(rows, uplink)
	var wirelessKbps int64
	var wirelessMeasured bool
	for _, r := range selected {
		delta, err := recordSingleInterface(ctx, tx, deviceID, r, at, uptimeNS)
		if err != nil {
			return nil, err
		}
		if delta.ok && monitoring.IsWirelessInterface(r.Name, r.Kind) {
			wirelessMeasured = true
			wirelessKbps += delta.rxKbps + delta.txKbps
		}
	}
	if wirelessMeasured {
		return &wirelessKbps, nil
	}
	return nil, nil
}

func currentUplinkName(ctx context.Context, tx *sql.Tx, deviceID string) string {
	var name string
	// ignored: Missing uplink row falls back to empty string.
	_ = tx.QueryRowContext(ctx,
		"SELECT name FROM monitoring_interfaces WHERE device_id=? AND is_uplink=1 LIMIT 1", deviceID,
	).Scan(&name)
	return name
}

func recordSingleInterface(
	ctx context.Context, tx *sql.Tx, deviceID string, r monitoring.InterfaceSample, at time.Time, uptimeNS int64,
) (ifaceDeltaResult, error) {
	nowSec, bucket := at.Unix(), bucketFloor(at, 60)
	var id int64
	var prev prevInterfaceCounters
	err := tx.QueryRowContext(ctx,
		`SELECT id, last_rx_bytes, last_tx_bytes, last_rx_errors, last_tx_errors, last_uptime_ns, last_at
		 FROM monitoring_interfaces WHERE device_id=? AND name=?`,
		deviceID, r.Name,
	).Scan(&id, &prev.rx, &prev.tx, &prev.rxErr, &prev.txErr, &prev.lastUp, &prev.lastAt)
	if err == sql.ErrNoRows {
		// ignored: Initial insert only needs error check; id is fetched on next cycle.
		_, err = insertMonitoringInterface(ctx, tx, deviceID, r, nowSec, uptimeNS)
		return ifaceDeltaResult{}, err
	}
	if err != nil {
		return ifaceDeltaResult{}, err
	}
	delta := computeInterfaceDeltas(r, prev, nowSec, uptimeNS)
	// ignored: Only the SQL error is consumed.
	if _, err = tx.ExecContext(ctx,
		`UPDATE monitoring_interfaces SET kind=?, running=?, disabled=?,
		 last_rx_bytes=?, last_tx_bytes=?, last_rx_errors=?, last_tx_errors=?,
		 last_link_up=?, last_uptime_ns=?, last_at=? WHERE id=?`,
		r.Kind, nullBoolPtr(r.Running), nullBoolPtr(r.Disabled),
		nullUintPtr(r.RxBytes), nullUintPtr(r.TxBytes), nullUintPtr(r.RxErrors), nullUintPtr(r.TxErrors),
		r.LastLinkUp, uptimeNS, nowSec, id,
	); err != nil || !delta.ok {
		return ifaceDeltaResult{}, err
	}
	return delta, upsertInterfaceBucket(ctx, tx, id, bucket, delta)
}

func upsertInterfaceBucket(ctx context.Context, tx *sql.Tx, id, bucket int64, d ifaceDeltaResult) error {
	const q = `INSERT INTO monitoring_interface_buckets (
 iface_id, resolution, bucket,
 rx_min_kbps, rx_sum_kbps, rx_max_kbps, rx_last_kbps,
 tx_min_kbps, tx_sum_kbps, tx_max_kbps, tx_last_kbps,
 samples, rx_errors, tx_errors, gap
) VALUES (?,60,?, ?,?,?,?, ?,?,?,?, 1,?,?,0)
ON CONFLICT(iface_id, resolution, bucket) DO UPDATE SET
 rx_min_kbps=min(rx_min_kbps, excluded.rx_min_kbps),
 rx_sum_kbps=rx_sum_kbps+excluded.rx_sum_kbps,
 rx_max_kbps=max(rx_max_kbps, excluded.rx_max_kbps),
 rx_last_kbps=excluded.rx_last_kbps,
 tx_min_kbps=min(tx_min_kbps, excluded.tx_min_kbps),
 tx_sum_kbps=tx_sum_kbps+excluded.tx_sum_kbps,
 tx_max_kbps=max(tx_max_kbps, excluded.tx_max_kbps),
 tx_last_kbps=excluded.tx_last_kbps,
 samples=samples+1, rx_errors=rx_errors+excluded.rx_errors, tx_errors=tx_errors+excluded.tx_errors`
	// ignored: Only the SQL error is consumed.
	_, err := tx.ExecContext(ctx, q, id, bucket,
		d.rxKbps, d.rxKbps, d.rxKbps, d.rxKbps,
		d.txKbps, d.txKbps, d.txKbps, d.txKbps,
		d.dRxErr, d.dTxErr,
	)
	return err
}

func insertMonitoringInterface(
	ctx context.Context, tx *sql.Tx, deviceID string, r monitoring.InterfaceSample, nowSec, uptimeNS int64,
) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO monitoring_interfaces (
		 device_id, name, kind, running, disabled,
		 last_rx_bytes, last_tx_bytes, last_rx_errors, last_tx_errors,
		 last_link_up, last_uptime_ns, last_at
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		deviceID, r.Name, r.Kind, nullBoolPtr(r.Running), nullBoolPtr(r.Disabled),
		nullUintPtr(r.RxBytes), nullUintPtr(r.TxBytes), nullUintPtr(r.RxErrors), nullUintPtr(r.TxErrors),
		r.LastLinkUp, uptimeNS, nowSec,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
