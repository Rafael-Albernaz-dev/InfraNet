package ipc

import (
	"context"
	"strings"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/monitoring"
)

// inspectMonitoringWindow is the stored window the inspector summarizes: it matches the
// default chart of the Monitoring tab, so a number here is the number on the screen.
const inspectMonitoringWindow = monitoring.Window24h

var inspectReadScopes = map[string]string{
	"sessions": "sessions", "sessoes": "sessions", "sessões": "sessions",
	"ppp-catalog": "ppp-catalog", "catalog": "ppp-catalog", "catalogo": "ppp-catalog", "catálogo": "ppp-catalog",
	"radio": "radio", "rádio": "radio",
	"health": "health", "saude": "health", "saúde": "health",
	"operations": "operations",
	"config":     "config", "configuration": "config", "configuracao": "config", "configuração": "config",
	"monitoring": "monitoring", "monitoramento": "monitoring",
	"ppp-context": "ppp-context", "contexto": "ppp-context",
}

func NormalizeInspectReadScope(scope string) (string, bool) {
	canonical, ok := inspectReadScopes[strings.ToLower(strings.TrimSpace(scope))]
	return canonical, ok
}

// InspectReadIsLocal reports scopes answered only from the collector database, with no
// command sent to the equipment.
func InspectReadIsLocal(scope string) bool {
	canonical, ok := NormalizeInspectReadScope(scope)
	return ok && (canonical == "monitoring" || canonical == "ppp-context")
}

// InspectSeriesSummary is one Monitoring series as the card shows it: no login, IP or MAC.
type InspectSeriesSummary struct {
	Kind              string   `json:"kind"`
	Code              string   `json:"code"`
	Window            string   `json:"window"`
	Points            int      `json:"points"`
	LastAt            int64    `json:"last_at,omitempty"`
	Now               *float64 `json:"now,omitempty"`
	Avg               *float64 `json:"avg,omitempty"`
	P95               *float64 `json:"p95,omitempty"`
	Min               *float64 `json:"min,omitempty"`
	Max               *float64 `json:"max,omitempty"`
	Gaps              int      `json:"gaps"`
	Supported         bool     `json:"supported"`
	UnsupportedReason string   `json:"unsupported_reason,omitempty"`
}

func inspectMonitoringKinds(role equipment.Role) []string {
	health := []string{monitoring.KindLatency, monitoring.KindCPU, monitoring.KindMem, monitoring.KindTemp, monitoring.KindVolt}
	switch role {
	case equipment.RoleConcentrator:
		return append([]string{monitoring.KindSessions, monitoring.KindTraffic}, health...)
	case equipment.RoleAP:
		return append([]string{monitoring.KindAPClients, monitoring.KindAPSignal,
			monitoring.KindAPTraffic, monitoring.KindAPCapacity}, health...)
	default:
		return health
	}
}

func summarizeInspectSeries(kind string, code foundation.Code, res *monitoring.SeriesResult) InspectSeriesSummary {
	out := InspectSeriesSummary{Kind: kind, Code: string(code), Window: inspectMonitoringWindow}
	if code != foundation.OK || res == nil {
		return out
	}
	out.Supported = res.Supported
	if !res.Supported {
		out.UnsupportedReason = res.UnsupportedReason
		return out
	}
	for _, p := range res.Points {
		if p.Samples > 0 {
			out.Points++
			out.LastAt = max(out.LastAt, p.At)
		}
	}
	s := res.Stats
	out.Now, out.Avg, out.P95, out.Min, out.Max, out.Gaps = s.Now, s.Avg, s.P95, s.Min, s.Max, s.Gaps
	return out
}

func (c *InspectClient) executeInspectMonitoringRead(
	ctx context.Context, d equipment.Device, report *InspectReadReport,
) foundation.Code {
	report.Code = string(foundation.OK)
	for _, kind := range inspectMonitoringKinds(d.Role) {
		r := c.authCall(ctx, Request{Op: "monitoring.series", Monitoring: &MonitoringSeriesInput{
			DeviceID: d.ID, Kind: kind, Window: inspectMonitoringWindow,
		}})
		var res *monitoring.SeriesResult
		if r.Data != nil && r.Data.Monitoring != nil {
			res = r.Data.Monitoring.Series
		}
		summary := summarizeInspectSeries(kind, r.Code, res)
		report.Series = append(report.Series, summary)
		report.Counts["series_"+summary.Code]++
		if summary.Code == string(foundation.OK) && !summary.Supported {
			report.Counts["series_unsupported"]++
		}
	}
	return foundation.OK
}

// addInspectTunnelCounts tells why sessions have no tunnel context and how many show a
// PPP-registry plan, so a real check never needs a login or an address.
func addInspectTunnelCounts(report *InspectReadReport, rows []equipment.PPRow) {
	for _, row := range rows {
		switch {
		case row.Context != nil && row.Context.Association == "associated":
			report.Counts["tunnel_associated"]++
		case row.TunnelReason != "":
			report.Counts["tunnel_"+string(row.TunnelReason)]++
		default:
			report.Counts["tunnel_unknown"]++
		}
		if row.CatalogProfile != "" {
			report.Counts["catalog_profile"]++
		}
	}
}
