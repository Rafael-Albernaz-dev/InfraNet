package monitoring

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	MaxMonitoredInterfaces = 24

	WindowLive = "10m"
	Window1h   = "1h"
	Window24h  = "24h"
	Window7d   = "7d"
	Window30d  = "30d"

	KindSessions   = "sessions"
	KindTraffic    = "traffic"
	KindInterface  = "interface"
	KindLatency    = "latency"
	KindCPU        = "cpu"
	KindMem        = "mem"
	KindTemp       = "temp"
	KindVolt       = "volt"
	KindAPClients  = "ap_clients"
	KindAPSignal   = "ap_signal"
	KindAPTraffic  = "ap_traffic"
	KindAPCapacity = "ap_capacity"

	DefaultChannelEfficiency = 0.62
	CapacityAlertFraction    = 0.80
)

type SeriesInput struct {
	DeviceID  string `json:"device_id"`
	Kind      string `json:"kind"`
	Window    string `json:"window"`
	Interface string `json:"interface,omitempty"`
	FromUnix  int64  `json:"from_unix,omitempty"`
	ToUnix    int64  `json:"to_unix,omitempty"`
}

type BucketPoint struct {
	At      int64    `json:"at"`
	Min     *float64 `json:"min,omitempty"`
	Avg     *float64 `json:"avg,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Min2    *float64 `json:"min2,omitempty"`
	Avg2    *float64 `json:"avg2,omitempty"`
	Max2    *float64 `json:"max2,omitempty"`
	Samples int      `json:"samples"`
	Gap     bool     `json:"gap,omitempty"`
	Drop    bool     `json:"drop,omitempty"`
}

type SeriesStats struct {
	Now  *float64 `json:"now,omitempty"`
	Avg  *float64 `json:"avg,omitempty"`
	P95  *float64 `json:"p95,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	Min  *float64 `json:"min,omitempty"`
	Gaps int      `json:"gaps"`
	Now2 *float64 `json:"now2,omitempty"`
	Avg2 *float64 `json:"avg2,omitempty"`
	P952 *float64 `json:"p952,omitempty"`
	Max2 *float64 `json:"max2,omitempty"`
}

type EventMarker struct {
	At     int64  `json:"at"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type SeriesResult struct {
	DeviceID          string        `json:"device_id"`
	Kind              string        `json:"kind"`
	Window            string        `json:"window"`
	StepSec           int           `json:"step_sec"`
	Interface         string        `json:"interface,omitempty"`
	LinkSpeedMbps     float64       `json:"link_speed_mbps,omitempty"`
	Points            []BucketPoint `json:"points"`
	Stats             SeriesStats   `json:"stats"`
	Markers           []EventMarker `json:"markers"`
	Supported         bool          `json:"supported"`
	UnsupportedReason string        `json:"unsupported_reason,omitempty"`
	PrunedAt          int64         `json:"pruned_at,omitempty"`
	OldestKept        int64         `json:"oldest_kept,omitempty"`
}

type InterfaceRow struct {
	Name         string   `json:"name"`
	Kind         string   `json:"kind,omitempty"`
	IsUplink     bool     `json:"is_uplink"`
	Running      *bool    `json:"running,omitempty"`
	Disabled     *bool    `json:"disabled,omitempty"`
	SpeedMbps    *float64 `json:"speed_mbps,omitempty"`
	RxNowMbps    *float64 `json:"rx_now_mbps,omitempty"`
	TxNowMbps    *float64 `json:"tx_now_mbps,omitempty"`
	RxAvg24hMbps *float64 `json:"rx_avg_24h_mbps,omitempty"`
	TxAvg24hMbps *float64 `json:"tx_avg_24h_mbps,omitempty"`
	Peak24hMbps  *float64 `json:"peak_24h_mbps,omitempty"`
	PeakUsagePct *float64 `json:"peak_usage_pct,omitempty"`
	Errors24h    int64    `json:"errors_24h"`
}

type InterfacesResult struct {
	DeviceID          string         `json:"device_id"`
	Uplink            string         `json:"uplink,omitempty"`
	Interfaces        []InterfaceRow `json:"interfaces"`
	Supported         bool           `json:"supported"`
	UnsupportedReason string         `json:"unsupported_reason,omitempty"`
}

type AvailabilityResult struct {
	DeviceID         string   `json:"device_id"`
	Uptime7dPct      *float64 `json:"uptime_7d_pct,omitempty"`
	Uptime30dPct     *float64 `json:"uptime_30d_pct,omitempty"`
	Loss24hPct       *float64 `json:"loss_24h_pct,omitempty"`
	LongestOutageSec *int64   `json:"longest_outage_sec,omitempty"`
	LongestOutageAt  string   `json:"longest_outage_at,omitempty"`
}

type APClientAirtime struct {
	Login          string   `json:"login,omitempty"`
	MAC            string   `json:"mac"`
	Interface      string   `json:"interface"`
	CPEID          string   `json:"cpe_id,omitempty"`
	SignalDBm      *float64 `json:"signal_dbm,omitempty"`
	CCQPct         *float64 `json:"ccq_pct,omitempty"`
	TxModMbps      *float64 `json:"tx_mod_mbps,omitempty"`
	RxModMbps      *float64 `json:"rx_mod_mbps,omitempty"`
	Peak24hMbps    *float64 `json:"peak_24h_mbps,omitempty"`
	AirtimePct     *float64 `json:"airtime_pct,omitempty"`
	Online         bool     `json:"online"`
	ConcentratorID string   `json:"concentrator_id,omitempty"`
	ObservationID  string   `json:"observation_id,omitempty"`
}

type APCapacityResult struct {
	DeviceID          string            `json:"device_id"`
	ThroughputNowMbps *float64          `json:"throughput_now_mbps,omitempty"`
	ThroughputP95Mbps *float64          `json:"throughput_p95_mbps,omitempty"`
	CapacityEstMbps   *float64          `json:"capacity_est_mbps,omitempty"`
	PeakUsagePct      *float64          `json:"peak_usage_pct,omitempty"`
	AirtimePct        *float64          `json:"airtime_pct,omitempty"`
	ClientsNow        int               `json:"clients_now"`
	HeadroomClients   *int              `json:"headroom_clients,omitempty"`
	ChannelWidthMHz   int               `json:"channel_width_mhz"`
	Efficiency        float64           `json:"efficiency"`
	Clients           []APClientAirtime `json:"clients"`
	Supported         bool              `json:"supported"`
	UnsupportedReason string            `json:"unsupported_reason,omitempty"`
}

type SeriesStore interface {
	MonitoringSeries(ctx context.Context, company string, in SeriesInput) (SeriesResult, Code)
	MonitoringInterfaces(ctx context.Context, company, deviceID string) (InterfacesResult, Code)
	MonitoringAvailability(ctx context.Context, company, deviceID string) (AvailabilityResult, Code)
	MonitoringAPCapacity(ctx context.Context, company, deviceID, window string) (APCapacityResult, Code)
	MonitoringLogAnalysis(ctx context.Context, company, deviceID, period string) (LogAnalysisResult, Code)
}

// SeriesRetentionCutoffs returns the M3 tier cutoffs (10s/1h, 1m/48h, 5m/7d, 1h/30d).
func SeriesRetentionCutoffs(at time.Time) (tenSecCut, minCut, fiveMinCut, hourCut int64) {
	return at.Add(-1 * time.Hour).Unix(),
		at.Add(-48 * time.Hour).Unix(),
		at.Add(-7 * 24 * time.Hour).Unix(),
		at.Add(-30 * 24 * time.Hour).Unix()
}

// WindowSpec maps a UI window name to bucket resolution and total span in seconds.
func WindowSpec(window string) (stepSec int, spanSec int, ok bool) {
	switch window {
	case WindowLive:
		return 10, 600, true
	case Window1h:
		return 10, 3600, true
	case Window24h, "":
		return 60, 86400, true
	case Window7d:
		return 300, 7 * 86400, true
	case Window30d:
		return 3600, 30 * 86400, true
	default:
		return 0, 0, false
	}
}

// ValidSeriesKind reports whether kind is a supported M3 series identifier.
func ValidSeriesKind(kind string) bool {
	switch kind {
	case KindSessions, KindTraffic, KindInterface, KindLatency,
		KindCPU, KindMem, KindTemp, KindVolt,
		KindAPClients, KindAPSignal, KindAPTraffic, KindAPCapacity:
		return true
	default:
		return false
	}
}

// ComputeSeriesStats derives Now, Avg, P95, Max, Min and gap count from bucket points.
func ComputeSeriesStats(points []BucketPoint) SeriesStats {
	var stats SeriesStats
	vals, vals2 := make([]float64, 0, len(points)), make([]float64, 0, len(points))
	inGap := false
	for _, p := range points {
		if p.Avg2 != nil {
			v2 := *p.Avg2
			vals2 = append(vals2, v2)
			stats.Now2 = floatPtr(v2)
			hi2 := v2
			if p.Max2 != nil {
				hi2 = *p.Max2
			}
			if stats.Max2 == nil || hi2 > *stats.Max2 {
				stats.Max2 = floatPtr(hi2)
			}
		}
		if p.Avg == nil {
			if !inGap {
				stats.Gaps++
				inGap = true
			}
			continue
		}
		inGap = false
		v := *p.Avg
		vals = append(vals, v)
		stats.Now = floatPtr(v)
		lo, hi := v, v
		if p.Min != nil {
			lo = *p.Min
		}
		if p.Max != nil {
			hi = *p.Max
		}
		if stats.Min == nil || lo < *stats.Min {
			stats.Min = floatPtr(lo)
		}
		if stats.Max == nil || hi > *stats.Max {
			stats.Max = floatPtr(hi)
		}

	}
	stats.Avg, stats.P95 = avgAndP95(vals)
	stats.Avg2, stats.P952 = avgAndP95(vals2)
	return stats
}

func avgAndP95(values []float64) (*float64, *float64) {
	if len(values) == 0 {
		return nil, nil
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	avg := sum / float64(len(values))
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	idx := int(math.Floor(float64(len(sorted)) * 0.95))
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return floatPtr(avg), floatPtr(sorted[idx])
}

func floatPtr(v float64) *float64 {
	return &v
}

// EstimateHeadroomClients computes how many additional clients fit before 80% capacity.
func EstimateHeadroomClients(capMbps, p95Mbps float64, clientsNow int) *int {
	if capMbps <= 0 || p95Mbps <= 0 || clientsNow <= 0 {
		return nil
	}
	perClient := p95Mbps / float64(clientsNow)
	if perClient <= 0 {
		return nil
	}
	headroom := int(math.Floor((capMbps*CapacityAlertFraction - p95Mbps) / perClient))
	if headroom < 0 {
		headroom = 0
	}
	return &headroom
}

// IsDynamicTunnelInterface filters out dynamic pppoe-in / l2tp-in / ovpn-in interfaces.
func IsDynamicTunnelInterface(name, kind string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	k := strings.ToLower(strings.TrimSpace(kind))
	if n == "" || strings.HasPrefix(n, "<pppoe-") || strings.HasPrefix(n, "pppoe-in") {
		return true
	}
	return k == "pppoe-in" || k == "l2tp-in" || k == "ovpn-in" || k == "pptp-in" || k == "sstp-in"
}

type InterfaceSample struct {
	Name       string
	Kind       string
	Running    *bool
	Disabled   *bool
	RxBytes    *uint64
	TxBytes    *uint64
	RxErrors   *uint64
	TxErrors   *uint64
	LastLinkUp string
}

// FilterStaticInterfaces selects up to MaxMonitoredInterfaces static interfaces prioritized by uplink and activity.
func FilterStaticInterfaces(rows []InterfaceSample, uplink string) []InterfaceSample {
	filtered := make([]InterfaceSample, 0, len(rows))
	for _, r := range rows {
		if IsDynamicTunnelInterface(r.Name, r.Kind) {
			continue
		}
		filtered = append(filtered, r)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		pi := interfacePriority(filtered[i], uplink)
		pj := interfacePriority(filtered[j], uplink)
		if pi != pj {
			return pi < pj
		}
		return ifaceTrafficSum(filtered[i]) > ifaceTrafficSum(filtered[j])
	})
	if len(filtered) > MaxMonitoredInterfaces {
		filtered = filtered[:MaxMonitoredInterfaces]
	}
	return filtered
}

func interfacePriority(r InterfaceSample, uplink string) int {
	if uplink != "" && r.Name == uplink {
		return 0
	}
	phys := isPhysicalInterface(r.Name, r.Kind)
	running := r.Running != nil && *r.Running
	if phys && running {
		return 1
	}
	if running {
		return 2
	}
	if phys {
		return 3
	}
	return 4
}

func isPhysicalInterface(name, kind string) bool {
	k := strings.ToLower(kind)
	n := strings.ToLower(name)
	return k == "ether" || k == "bonding" || IsWirelessInterface(name, kind) ||
		strings.HasPrefix(n, "sfp") || strings.HasPrefix(n, "ether")
}

const RouterOSWirelessInterfaceKind = "wlan"

func IsWirelessInterface(name, kind string) bool {
	return strings.EqualFold(kind, RouterOSWirelessInterfaceKind) ||
		strings.HasPrefix(strings.ToLower(name), RouterOSWirelessInterfaceKind)
}

func ifaceTrafficSum(r InterfaceSample) uint64 {
	var sum uint64
	if r.RxBytes != nil {
		sum += *r.RxBytes
	}
	if r.TxBytes != nil {
		sum += *r.TxBytes
	}
	return sum
}

func (s *Service) MonitoringSeries(ctx context.Context, q Command, in SeriesInput) (SeriesResult, Code) {
	store, ok := s.store.(SeriesStore)
	if !ok {
		return SeriesResult{}, Unavailable
	}
	return store.MonitoringSeries(ctx, q.Scope.Profile, in)
}

func (s *Service) MonitoringInterfaces(ctx context.Context, q Command, deviceID string) (InterfacesResult, Code) {
	store, ok := s.store.(SeriesStore)
	if !ok {
		return InterfacesResult{}, Unavailable
	}
	return store.MonitoringInterfaces(ctx, q.Scope.Profile, deviceID)
}

func (s *Service) MonitoringAvailability(ctx context.Context, q Command, deviceID string) (AvailabilityResult, Code) {
	store, ok := s.store.(SeriesStore)
	if !ok {
		return AvailabilityResult{}, Unavailable
	}
	return store.MonitoringAvailability(ctx, q.Scope.Profile, deviceID)
}

func (s *Service) MonitoringAPCapacity(ctx context.Context, q Command, deviceID, window string) (APCapacityResult, Code) {
	store, ok := s.store.(SeriesStore)
	if !ok {
		return APCapacityResult{}, Unavailable
	}
	return store.MonitoringAPCapacity(ctx, q.Scope.Profile, deviceID, window)
}

func (s *Service) MonitoringLogAnalysis(ctx context.Context, q Command, deviceID, period string) (LogAnalysisResult, Code) {
	store, ok := s.store.(SeriesStore)
	if !ok {
		return LogAnalysisResult{}, Unavailable
	}
	return store.MonitoringLogAnalysis(ctx, q.Scope.Profile, deviceID, period)
}
