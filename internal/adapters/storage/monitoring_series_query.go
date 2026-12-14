package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

const unsupportedContinuousReason = "Esta versão/família ainda não é lida continuamente"

func (s *Store) MonitoringSeries(ctx context.Context, company string, in monitoring.SeriesInput) (monitoring.SeriesResult, equipment.Code) {
	return readMonitoring(
		ctx, s, company, monitoring.SeriesResult{},
		func(ctx context.Context, q monitoringQuery) (monitoring.SeriesResult, equipment.Code) {
			return q.readSeries(ctx, in)
		},
	)
}

func (s monitoringQuery) readSeries(ctx context.Context, in monitoring.SeriesInput) (monitoring.SeriesResult, equipment.Code) {
	var out monitoring.SeriesResult
	if !monitoring.ValidSeriesKind(in.Kind) {
		return out, equipment.Invalid
	}
	step, span, ok := monitoring.WindowSpec(in.Window)
	if !ok {
		return out, equipment.Invalid
	}
	devRole, devFamily, exists, err := s.deviceRoleFamily(ctx, in.DeviceID)
	if err != nil {
		return out, equipment.Unavailable
	}
	if !exists {
		return out, equipment.Invalid
	}
	now := monitoringNow().UTC().Unix()
	toUnix := now
	fromUnix := now - int64(span)
	if in.FromUnix > 0 && in.ToUnix > in.FromUnix {
		fromUnix, toUnix = in.FromUnix, in.ToUnix
	}
	out = monitoring.SeriesResult{
		DeviceID:  in.DeviceID,
		Kind:      in.Kind,
		Window:    in.Window,
		StepSec:   step,
		Interface: in.Interface,
		Points:    []monitoring.BucketPoint{},
		Markers:   []monitoring.EventMarker{},
		Supported: true,
	}
	if !continuousSupported(devRole, devFamily, in.Kind) {
		out.Supported = false
		out.UnsupportedReason = unsupportedContinuousReason
		return out, equipment.OK
	}
	var pts []monitoring.BucketPoint
	if isInterfaceKind(in.Kind) {
		window := interfaceSeriesWindow{kind: in.Kind, step: step, fromUnix: fromUnix, toUnix: toUnix}
		pts, out.Interface, out.LinkSpeedMbps, err = s.queryInterfaceSeries(ctx, in.DeviceID, in.Interface, window)
	} else {
		pts, err = s.queryDeviceSeries(ctx, in.DeviceID, in.Kind, step, fromUnix, toUnix)
	}
	if err != nil {
		return out, equipment.Unavailable
	}
	out.Points = pts
	out.Stats = monitoring.ComputeSeriesStats(pts)
	applyAPCapacitySupport(&out)
	out.Markers = s.queryEventMarkers(ctx, in.DeviceID, fromUnix, toUnix)
	out.PrunedAt, out.OldestKept = s.readSeriesLimitMeta(ctx)
	return out, equipment.OK
}

func applyAPCapacitySupport(out *monitoring.SeriesResult) {
	if out.Kind == monitoring.KindAPCapacity && out.Stats.Now2 == nil {
		out.Points = []monitoring.BucketPoint{}
		out.Stats = monitoring.SeriesStats{}
		out.Supported = false
		out.UnsupportedReason = "Sem leituras salvas neste período (ou esta versão não informa este campo)."
	}
}

func continuousSupported(role, family, kind string) bool {
	if kind == monitoring.KindLatency {
		return true
	}
	if role == string(equipment.RoleAP) {
		f := strings.ToLower(strings.TrimSpace(family))
		if strings.Contains(f, "airos") || strings.Contains(f, "wom") || strings.Contains(f, "wifiwave2") {
			return false
		}
	}
	return true
}

func isInterfaceKind(kind string) bool {
	return kind == monitoring.KindTraffic || kind == monitoring.KindInterface || kind == monitoring.KindAPTraffic
}

func (s monitoringQuery) deviceRoleFamily(ctx context.Context, deviceID string) (string, string, bool, error) {
	var role, family string
	err := s.QueryRowContext(ctx,
		`SELECT d.role, COALESCE((SELECT json_extract(p.body,'$.family') FROM radio_profiles p WHERE p.device_id=d.id), '')
		 FROM devices d WHERE d.id=?`, deviceID).Scan(&role, &family)
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	return role, family, err == nil, err
}

func (s monitoringQuery) readSeriesLimitMeta(ctx context.Context) (int64, int64) {
	var prunedAt, oldestKept int64
	// ignored: Missing row defaults to zeroes.
	_ = s.QueryRowContext(ctx, "SELECT pruned_at, oldest_kept FROM monitoring_series_limits WHERE singleton=1").
		Scan(&prunedAt, &oldestKept)
	return prunedAt, oldestKept
}

type seriesColSpec struct {
	minCol, sumCol, maxCol, nCol     string
	min2Col, sum2Col, max2Col, n2Col string
	scale                            float64
	scale2                           float64
}

func deviceSeriesSpec(kind string) seriesColSpec {
	switch kind {
	case monitoring.KindSessions, monitoring.KindAPClients:
		return seriesColSpec{minCol: "sessions_min", sumCol: "sessions_sum", maxCol: "sessions_max", nCol: "sessions_n", scale: 1}
	case monitoring.KindCPU:
		return seriesColSpec{minCol: "cpu_min_x10", sumCol: "cpu_sum_x10", maxCol: "cpu_max_x10", nCol: "cpu_n", scale: 10}
	case monitoring.KindMem:
		return seriesColSpec{minCol: "mem_min_x10", sumCol: "mem_sum_x10", maxCol: "mem_max_x10", nCol: "mem_n", scale: 10}
	case monitoring.KindTemp:
		return seriesColSpec{minCol: "temp_min_x10", sumCol: "temp_sum_x10", maxCol: "temp_max_x10", nCol: "temp_n", scale: 10}
	case monitoring.KindVolt:
		return seriesColSpec{minCol: "volt_min_x10", sumCol: "volt_sum_x10", maxCol: "volt_max_x10", nCol: "volt_n", scale: 10}
	case monitoring.KindLatency:
		return seriesColSpec{minCol: "ping_min_x10", sumCol: "ping_sum_x10", maxCol: "ping_max_x10", nCol: "ping_rtt_n", scale: 10}
	case monitoring.KindAPSignal:
		return seriesColSpec{
			minCol: "sig_min_x10", sumCol: "sig_sum_x10", maxCol: "sig_max_x10", nCol: "sig_n", scale: 10,
			min2Col: "noise_min_x10", sum2Col: "noise_sum_x10", max2Col: "noise_max_x10", n2Col: "noise_n", scale2: 10,
		}
	case monitoring.KindAPCapacity:
		return seriesColSpec{
			minCol: "ap_tp_min_kbps", sumCol: "ap_tp_sum_kbps", maxCol: "ap_tp_max_kbps", nCol: "ap_tp_n", scale: 1000,
			min2Col: "ap_cap_min_kbps", sum2Col: "ap_cap_sum_kbps", max2Col: "ap_cap_max_kbps", n2Col: "ap_cap_n", scale2: 1000,
		}
	default:
		return seriesColSpec{minCol: "sessions_min", sumCol: "sessions_sum", maxCol: "sessions_max", nCol: "sessions_n", scale: 1}
	}
}

func (s monitoringQuery) queryDeviceSeries(
	ctx context.Context, deviceID, kind string, step int, fromUnix, toUnix int64,
) ([]monitoring.BucketPoint, error) {
	spec := deviceSeriesSpec(kind)
	resCond := deviceResolutionClause(step)
	sel2 := "NULL, NULL, NULL, 0"
	if spec.n2Col != "" {
		sel2 = fmt.Sprintf("min(m.%s), sum(m.%s), max(m.%s), sum(m.%s)", spec.min2Col, spec.sum2Col, spec.max2Col, spec.n2Col)
	}
	query := fmt.Sprintf(`SELECT (m.bucket/?)*? AS b,
 min(m.%s), sum(m.%s), max(m.%s), sum(m.%s),
 %s, max(m.gap), max(m.drop_seen)
 FROM monitoring_device_buckets m
 WHERE m.device_id=? AND m.bucket>=? AND m.bucket<=? AND (%s)
 GROUP BY b ORDER BY b ASC`,
		spec.minCol, spec.sumCol, spec.maxCol, spec.nCol, sel2, resCond)
	rows, err := s.QueryContext(ctx, query, step, step, deviceID, fromUnix, toUnix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []monitoring.BucketPoint{}
	for rows.Next() {
		pt, err := scanSeriesRow(rows, spec.scale, spec.scale2)
		if err != nil {
			return nil, err
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

func scanSeriesRow(rows *sql.Rows, scale, scale2 float64) (monitoring.BucketPoint, error) {
	var b int64
	var mn, sm, mx, n, mn2, sm2, mx2, n2 sql.NullInt64
	var gap, drop int
	if err := rows.Scan(&b, &mn, &sm, &mx, &n, &mn2, &sm2, &mx2, &n2, &gap, &drop); err != nil {
		return monitoring.BucketPoint{}, err
	}
	pt := monitoring.BucketPoint{At: b, Samples: int(n.Int64), Gap: gap == 1, Drop: drop == 1}
	if n.Valid && n.Int64 > 0 && sm.Valid {
		pt.Min = scaledPtr(mn, scale)
		avg := (float64(sm.Int64) / float64(n.Int64)) / scale
		pt.Avg = &avg
		pt.Max = scaledPtr(mx, scale)
	}
	if scale2 > 0 && n2.Valid && n2.Int64 > 0 {
		pt.Min2 = scaledPtr(mn2, scale2)
		avg2 := (float64(sm2.Int64) / float64(n2.Int64)) / scale2
		pt.Avg2 = &avg2
		pt.Max2 = scaledPtr(mx2, scale2)
	}
	return pt, nil
}

func scaledPtr(v sql.NullInt64, scale float64) *float64 {
	if !v.Valid {
		return nil
	}
	f := float64(v.Int64) / scale
	return &f
}

// deviceResolutionClause selects exactly one resolution per time slot (finest available),
// preventing overlap between 10s/60s ping buckets and between 60s/300s/3600s backfilled buckets.
func deviceResolutionClause(step int) string {
	no10 := `NOT EXISTS (SELECT 1 FROM monitoring_device_buckets f ` +
		`WHERE f.device_id=m.device_id AND f.resolution=10 AND f.bucket>=m.bucket AND f.bucket<m.bucket+60)`
	no60In300 := `NOT EXISTS (SELECT 1 FROM monitoring_device_buckets f ` +
		`WHERE f.device_id=m.device_id AND f.resolution=60 AND f.bucket>=m.bucket AND f.bucket<m.bucket+300)`
	noFinerIn3600 := `NOT EXISTS (SELECT 1 FROM monitoring_device_buckets f ` +
		`WHERE f.device_id=m.device_id AND f.resolution IN (60,300) AND f.bucket>=m.bucket AND f.bucket<m.bucket+3600)`
	switch {
	case step <= 10:
		return `m.resolution=10 OR (m.resolution=60 AND ` + no10 + `)`
	case step <= 60:
		return `m.resolution=60 OR (m.resolution=3600 AND ` + noFinerIn3600 + `)`
	case step <= 300:
		return `m.resolution=60 OR (m.resolution=300 AND ` + no60In300 + `) OR (m.resolution=3600 AND ` + noFinerIn3600 + `)`
	default:
		return `m.resolution=60 OR (m.resolution=300 AND ` + no60In300 + `) OR (m.resolution=3600 AND ` + noFinerIn3600 + `)`
	}
}

func interfaceResolutionClause(step int) string {
	no10 := `NOT EXISTS (SELECT 1 FROM monitoring_interface_buckets f ` +
		`WHERE f.iface_id=m.iface_id AND f.resolution=10 AND f.bucket>=m.bucket AND f.bucket<m.bucket+60)`
	no60In300 := `NOT EXISTS (SELECT 1 FROM monitoring_interface_buckets f ` +
		`WHERE f.iface_id=m.iface_id AND f.resolution=60 AND f.bucket>=m.bucket AND f.bucket<m.bucket+300)`
	noFinerIn3600 := `NOT EXISTS (SELECT 1 FROM monitoring_interface_buckets f ` +
		`WHERE f.iface_id=m.iface_id AND f.resolution IN (60,300) AND f.bucket>=m.bucket AND f.bucket<m.bucket+3600)`
	switch {
	case step <= 10:
		return `m.resolution=10 OR (m.resolution=60 AND ` + no10 + `)`
	case step <= 60:
		return `m.resolution=60`
	case step <= 300:
		return `m.resolution=60 OR (m.resolution=300 AND ` + no60In300 + `)`
	default:
		return `m.resolution=60 OR (m.resolution=300 AND ` + no60In300 + `) OR (m.resolution=3600 AND ` + noFinerIn3600 + `)`
	}
}

type interfaceSeriesWindow struct {
	kind             string
	step             int
	fromUnix, toUnix int64
}

type seriesInterface struct {
	id       int64
	name     string
	speedBPS sql.NullInt64
}

func (s monitoringQuery) resolveSeriesInterface(
	ctx context.Context, deviceID, name string, window interfaceSeriesWindow,
) (seriesInterface, error) {
	var iface seriesInterface
	if name != "" {
		err := s.QueryRowContext(ctx,
			"SELECT id, name, speed_bps FROM monitoring_interfaces WHERE device_id=? AND name=?",
			deviceID, name).Scan(&iface.id, &iface.name, &iface.speedBPS)
		return iface, err
	}
	query := fmt.Sprintf(`SELECT i.id, i.name, i.speed_bps FROM monitoring_interfaces i
        WHERE i.device_id=? AND (?<>? OR lower(i.kind)=? OR lower(i.name) LIKE ?)
        ORDER BY (SELECT 1.0 * sum(m.rx_sum_kbps+m.tx_sum_kbps) / NULLIF(sum(m.samples),0)
            FROM monitoring_interface_buckets m
            WHERE m.iface_id=i.id AND m.bucket>=? AND m.bucket<=? AND (%s)) DESC,
        i.name ASC LIMIT 1`, interfaceResolutionClause(window.step))
	wireless := monitoring.RouterOSWirelessInterfaceKind
	err := s.QueryRowContext(ctx, query, deviceID, window.kind, monitoring.KindAPTraffic,
		wireless, wireless+"%", window.fromUnix, window.toUnix).
		Scan(&iface.id, &iface.name, &iface.speedBPS)
	return iface, err
}

func (s monitoringQuery) queryInterfaceSeries(
	ctx context.Context, deviceID, ifaceName string, window interfaceSeriesWindow,
) ([]monitoring.BucketPoint, string, float64, error) {
	iface, err := s.resolveSeriesInterface(ctx, deviceID, ifaceName, window)
	if err == sql.ErrNoRows {
		return []monitoring.BucketPoint{}, ifaceName, 0, nil
	}
	if err != nil {
		return nil, "", 0, err
	}
	speedMbps := float64(iface.speedBPS.Int64) / 1_000_000.0
	query := fmt.Sprintf(`SELECT (m.bucket/?)*? AS b,
 min(m.rx_min_kbps), sum(m.rx_sum_kbps), max(m.rx_max_kbps), sum(m.samples),
 min(m.tx_min_kbps), sum(m.tx_sum_kbps), max(m.tx_max_kbps), sum(m.samples),
 max(m.gap), 0
 FROM monitoring_interface_buckets m
 WHERE m.iface_id=? AND m.bucket>=? AND m.bucket<=? AND (%s)
 GROUP BY b ORDER BY b ASC`, interfaceResolutionClause(window.step))
	rows, err := s.QueryContext(ctx, query, window.step, window.step, iface.id, window.fromUnix, window.toUnix)
	if err != nil {
		return nil, iface.name, speedMbps, err
	}
	defer rows.Close()
	out := []monitoring.BucketPoint{}
	for rows.Next() {
		pt, err := scanSeriesRow(rows, 1000.0, 1000.0)
		if err != nil {
			return nil, iface.name, speedMbps, err
		}
		out = append(out, pt)
	}
	return out, iface.name, speedMbps, rows.Err()
}

func (s monitoringQuery) queryEventMarkers(ctx context.Context, deviceID string, fromUnix, toUnix int64) []monitoring.EventMarker {
	fromStr := equipment.PPTime(time.Unix(fromUnix, 0).UTC())
	toStr := equipment.PPTime(time.Unix(toUnix, 0).UTC())
	rows, err := s.QueryContext(ctx,
		`SELECT kind, started_at, subject, before_value, after_value, reason
		 FROM events WHERE device_id=? AND started_at>=? AND started_at<=?
		 AND kind IN ('REBOOT','POWER_REBOOT','CONFIG_CHANGE','OFFLINE','HEALTH_SPIKE')
		 ORDER BY started_at ASC LIMIT 40`,
		deviceID, fromStr, toStr)
	if err != nil {
		return []monitoring.EventMarker{}
	}
	defer rows.Close()
	out := []monitoring.EventMarker{}
	for rows.Next() {
		var kind, started, subj, before, after, reason string
		if rows.Scan(&kind, &started, &subj, &before, &after, &reason) != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, started)
		if err != nil {
			continue
		}
		out = append(out, formatEventMarker(at.Unix(), kind, subj, before, after, reason))
	}
	return out
}

func formatEventMarker(at int64, kind, subj, before, after, reason string) monitoring.EventMarker {
	switch kind {
	case "REBOOT", "POWER_REBOOT":
		det := "Reinício"
		if kind == "POWER_REBOOT" {
			det = "Reinício · energia"
		}
		if before != "" && after != "" {
			det += " · " + before + " → " + after
		}
		return monitoring.EventMarker{At: at, Kind: kind, Label: "Reinício", Detail: det}
	case "CONFIG_CHANGE":
		det := "Mudança de configuração"
		if subj != "" {
			det += " · " + subj
		}
		return monitoring.EventMarker{At: at, Kind: kind, Label: "Configuração", Detail: det}
	case "HEALTH_SPIKE":
		det := strings.TrimSpace(subj + " " + before + " → " + after)
		return monitoring.EventMarker{At: at, Kind: kind, Label: "Variação", Detail: det}
	default:
		det := "Sem resposta ao ping"
		if reason != "" {
			det += " · " + reason
		}
		return monitoring.EventMarker{At: at, Kind: kind, Label: "Sem resposta", Detail: det}
	}
}
