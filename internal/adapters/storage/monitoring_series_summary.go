package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

func (s *Store) MonitoringInterfaces(ctx context.Context, company, deviceID string) (monitoring.InterfacesResult, equipment.Code) {
	out := monitoring.InterfacesResult{
		DeviceID:   deviceID,
		Interfaces: []monitoring.InterfaceRow{},
		Supported:  true,
	}
	return readMonitoring(
		ctx, s, company, out,
		func(ctx context.Context, q monitoringQuery) (monitoring.InterfacesResult, equipment.Code) {
			return q.readInterfaces(ctx, out)
		},
	)
}

func (s monitoringQuery) readInterfaces(
	ctx context.Context, out monitoring.InterfacesResult,
) (monitoring.InterfacesResult, equipment.Code) {
	cut24 := monitoringNow().UTC().Add(-24 * time.Hour).Unix()
	const query = `SELECT i.id, i.name, i.kind, i.is_uplink, i.running, i.disabled, i.speed_bps,
 (SELECT b.rx_last_kbps FROM monitoring_interface_buckets b
  WHERE b.iface_id=i.id AND b.resolution=60 ORDER BY b.bucket DESC LIMIT 1),
 (SELECT b.tx_last_kbps FROM monitoring_interface_buckets b
  WHERE b.iface_id=i.id AND b.resolution=60 ORDER BY b.bucket DESC LIMIT 1),
 COALESCE((SELECT sum(b.rx_sum_kbps)/NULLIF(sum(b.samples),0)
  FROM monitoring_interface_buckets b WHERE b.iface_id=i.id AND b.resolution=60 AND b.bucket>=?), -1),
 COALESCE((SELECT sum(b.tx_sum_kbps)/NULLIF(sum(b.samples),0)
  FROM monitoring_interface_buckets b WHERE b.iface_id=i.id AND b.resolution=60 AND b.bucket>=?), -1),
 COALESCE((SELECT max(max(COALESCE(b.rx_max_kbps,0), COALESCE(b.tx_max_kbps,0)))
  FROM monitoring_interface_buckets b WHERE b.iface_id=i.id AND b.resolution=60 AND b.bucket>=?), -1),
 COALESCE((SELECT sum(b.rx_errors+b.tx_errors)
  FROM monitoring_interface_buckets b WHERE b.iface_id=i.id AND b.resolution=60 AND b.bucket>=?), 0)
 FROM monitoring_interfaces i WHERE i.device_id=?
 ORDER BY i.is_uplink DESC, COALESCE(i.running,0) DESC, i.name ASC LIMIT 24`
	rows, err := s.QueryContext(ctx, query, cut24, cut24, cut24, cut24, out.DeviceID)
	if err != nil {
		return out, equipment.Unavailable
	}
	defer rows.Close()
	for rows.Next() {
		r, ok := scanInterfaceSummary(rows)
		if !ok {
			return out, equipment.Unavailable
		}
		if r.IsUplink && out.Uplink == "" {
			out.Uplink = r.Name
		}
		out.Interfaces = append(out.Interfaces, r)
	}
	if rows.Err() != nil {
		return out, equipment.Unavailable
	}
	if out.Uplink == "" && len(out.Interfaces) > 0 {
		out.Uplink = out.Interfaces[0].Name
	}
	return out, equipment.OK
}

func scanInterfaceSummary(rows *sql.Rows) (monitoring.InterfaceRow, bool) {
	var id, errs int64
	var isUp int
	var run, dis, speed, rxNow, txNow sql.NullInt64
	var rxAvg, txAvg, peak int64
	var r monitoring.InterfaceRow
	err := rows.Scan(
		&id, &r.Name, &r.Kind, &isUp, &run, &dis, &speed,
		&rxNow, &txNow, &rxAvg, &txAvg, &peak, &errs,
	)
	if err != nil {
		return r, false
	}
	r.IsUplink = isUp == 1
	r.Errors24h = errs
	r.Running = nullBoolOut(run)
	r.Disabled = nullBoolOut(dis)
	if speed.Valid && speed.Int64 > 0 {
		mbps := float64(speed.Int64) / 1_000_000.0
		r.SpeedMbps = &mbps
	}
	r.RxNowMbps = scaledPtr(rxNow, 1000.0)
	r.TxNowMbps = scaledPtr(txNow, 1000.0)
	r.RxAvg24hMbps = nonNegScaledPtr(rxAvg, 1000.0)
	r.TxAvg24hMbps = nonNegScaledPtr(txAvg, 1000.0)
	r.Peak24hMbps = nonNegScaledPtr(peak, 1000.0)
	if r.Peak24hMbps != nil && r.SpeedMbps != nil && *r.SpeedMbps > 0 {
		pct := (*r.Peak24hMbps / *r.SpeedMbps) * 100.0
		r.PeakUsagePct = &pct
	}
	return r, true
}

func nullBoolOut(v sql.NullInt64) *bool {
	if !v.Valid {
		return nil
	}
	b := v.Int64 == 1
	return &b
}

func nonNegScaledPtr(v int64, scale float64) *float64 {
	if v < 0 {
		return nil
	}
	f := float64(v) / scale
	return &f
}

func (s *Store) MonitoringAvailability(
	ctx context.Context, company, deviceID string,
) (monitoring.AvailabilityResult, equipment.Code) {
	out := monitoring.AvailabilityResult{DeviceID: deviceID}
	return readMonitoring(
		ctx, s, company, out,
		func(ctx context.Context, q monitoringQuery) (monitoring.AvailabilityResult, equipment.Code) {
			now := monitoringNow().UTC()
			out.Uptime7dPct = q.queryUptimePct(ctx, deviceID, now.Add(-7*24*time.Hour).Unix())
			out.Uptime30dPct = q.queryUptimePct(ctx, deviceID, now.Add(-30*24*time.Hour).Unix())
			out.Loss24hPct = q.queryLossPct(ctx, deviceID, now.Add(-24*time.Hour).Unix())
			return out, equipment.OK
		},
	)
}

func (s monitoringQuery) queryUptimePct(ctx context.Context, deviceID string, since int64) *float64 {
	var probes, replies sql.NullInt64
	q := `SELECT sum(m.ping_probes), sum(m.ping_replies) FROM monitoring_device_buckets m
 WHERE m.device_id=? AND m.bucket>=? AND (` + deviceResolutionClause(3600) + `)`
	if err := s.QueryRowContext(ctx, q, deviceID, since).Scan(&probes, &replies); err != nil {
		return nil
	}
	if !probes.Valid || probes.Int64 <= 0 {
		return nil
	}
	pct := (float64(replies.Int64) / float64(probes.Int64)) * 100.0
	return &pct
}

func (s monitoringQuery) queryLossPct(ctx context.Context, deviceID string, since int64) *float64 {
	var probes, replies sql.NullInt64
	const q = `SELECT sum(ping_probes), sum(ping_replies) FROM monitoring_device_buckets
 WHERE device_id=? AND resolution=60 AND bucket>=?`
	if err := s.QueryRowContext(ctx, q, deviceID, since).Scan(&probes, &replies); err != nil {
		return nil
	}
	if !probes.Valid || probes.Int64 <= 0 {
		return nil
	}
	loss := (float64(probes.Int64-replies.Int64) / float64(probes.Int64)) * 100.0
	return &loss
}

func (s *Store) MonitoringAPCapacity(
	ctx context.Context, company, deviceID, window string,
) (monitoring.APCapacityResult, equipment.Code) {
	out := monitoring.APCapacityResult{
		DeviceID:        deviceID,
		ChannelWidthMHz: 20,
		Efficiency:      monitoring.DefaultChannelEfficiency,
		Clients:         []monitoring.APClientAirtime{},
		Supported:       true,
	}
	return readMonitoring(
		ctx, s, company, out,
		func(ctx context.Context, q monitoringQuery) (monitoring.APCapacityResult, equipment.Code) {
			return q.readAPCapacity(ctx, out, window)
		},
	)
}

func (s monitoringQuery) readAPCapacity(
	ctx context.Context, out monitoring.APCapacityResult, window string,
) (monitoring.APCapacityResult, equipment.Code) {
	series, code := s.readSeries(ctx, monitoring.SeriesInput{
		DeviceID: out.DeviceID, Kind: monitoring.KindAPCapacity, Window: window,
	})
	if code != equipment.OK {
		return out, code
	}
	if !series.Supported {
		out.Supported = false
		out.UnsupportedReason = series.UnsupportedReason
		return out, equipment.OK
	}
	out.ThroughputNowMbps = series.Stats.Now
	out.ThroughputP95Mbps = series.Stats.P95
	out.CapacityEstMbps = series.Stats.Now2
	if out.ThroughputP95Mbps != nil && out.CapacityEstMbps != nil && *out.CapacityEstMbps > 0 {
		pct := (*out.ThroughputP95Mbps / *out.CapacityEstMbps) * 100.0
		out.PeakUsagePct = &pct
	}
	clients, airSum, code := s.loadAPCapacityClients(ctx, out.DeviceID)
	if code != equipment.OK {
		return out, code
	}
	out.Clients = clients
	out.ClientsNow = len(clients)
	if airSum > 0 {
		capped := min(100.0, airSum)
		out.AirtimePct = &capped
	}
	if out.CapacityEstMbps != nil && out.ThroughputP95Mbps != nil {
		out.HeadroomClients = monitoring.EstimateHeadroomClients(
			*out.CapacityEstMbps, *out.ThroughputP95Mbps, out.ClientsNow,
		)
	}
	return out, equipment.OK
}

func (s monitoringQuery) loadAPCapacityClients(
	ctx context.Context, deviceID string,
) ([]monitoring.APClientAirtime, float64, equipment.Code) {
	cutRecent := monitoringNow().UTC().Add(-15 * time.Minute).Unix()
	const q = `SELECT c.mac, c.iface_name, c.signal_x10, c.ccq_x10,
 c.tx_mod_kbps, c.rx_mod_kbps, c.peak_24h_kbps, c.airtime_pct_x10,
 COALESCE((SELECT l.login FROM cpe_logins l WHERE lower(l.mac)=lower(c.mac) LIMIT 1), '')
 FROM monitoring_ap_clients c WHERE c.device_id=? AND c.last_at>=?
 ORDER BY COALESCE(c.airtime_pct_x10,0) DESC, COALESCE(c.peak_24h_kbps,0) DESC LIMIT 64`
	rows, err := s.QueryContext(ctx, q, deviceID, cutRecent)
	if err != nil {
		return nil, 0, equipment.Unavailable
	}
	defer rows.Close()
	clients := []monitoring.APClientAirtime{}
	airSum := 0.0
	for rows.Next() {
		var mac, iface, login string
		var sig, ccq, txM, rxM, peak, air sql.NullInt64
		if rows.Scan(&mac, &iface, &sig, &ccq, &txM, &rxM, &peak, &air, &login) != nil {
			continue
		}
		item := monitoring.APClientAirtime{
			MAC: mac, Interface: iface, Login: login,
			SignalDBm: scaledPtr(sig, 10.0), CCQPct: scaledPtr(ccq, 10.0),
			TxModMbps: scaledPtr(txM, 1000.0), RxModMbps: scaledPtr(rxM, 1000.0),
			Peak24hMbps: scaledPtr(peak, 1000.0), AirtimePct: scaledPtr(air, 10.0),
			Online: true,
		}
		if item.AirtimePct != nil {
			airSum += *item.AirtimePct
		}
		clients = append(clients, item)
	}
	if rows.Err() != nil {
		return nil, 0, equipment.Unavailable
	}
	return clients, airSum, equipment.OK
}
