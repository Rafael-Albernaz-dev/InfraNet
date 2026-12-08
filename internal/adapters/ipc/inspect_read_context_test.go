package ipc

import (
	"testing"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/monitoring"
)

func TestInspectReadScopesKeepOldNamesAndAddLocalReads(t *testing.T) {
	for scope, want := range map[string]string{
		"sessões": "sessions", "catálogo": "ppp-catalog", "saude": "health", "configuração": "config",
		"Monitoramento": "monitoring", " ppp-context ": "ppp-context",
	} {
		if got, ok := NormalizeInspectReadScope(scope); !ok || got != want {
			t.Fatalf("%q: got %q %v", scope, got, ok)
		}
	}
	for scope, local := range map[string]bool{
		"monitoring": true, "contexto": true, "sessions": false, "radio": false, "config": false, "x": false,
	} {
		if InspectReadIsLocal(scope) != local {
			t.Fatalf("%q local=%v", scope, !local)
		}
	}
}

func TestInspectMonitoringKindsFollowTheRole(t *testing.T) {
	conc := inspectMonitoringKinds(equipment.RoleConcentrator)
	ap := inspectMonitoringKinds(equipment.RoleAP)
	if conc[0] != monitoring.KindSessions || ap[0] != monitoring.KindAPClients {
		t.Fatalf("role series first: %v / %v", conc, ap)
	}
	for _, kind := range append(append([]string{}, conc...), ap...) {
		if !monitoring.ValidSeriesKind(kind) {
			t.Fatalf("invalid kind %q", kind)
		}
	}
	if other := inspectMonitoringKinds(equipment.RoleCPE); len(other) != 5 || other[0] != monitoring.KindLatency {
		t.Fatalf("other roles read health only: %v", other)
	}
}

func TestInspectSeriesSummaryMatchesTheCardStatistics(t *testing.T) {
	now, avg, mx := 36.0, 31.5, 54.0
	res := &monitoring.SeriesResult{Supported: true, Points: []monitoring.BucketPoint{
		{At: 60, Samples: 1}, {At: 120, Gap: true}, {At: 180, Samples: 2},
	}, Stats: monitoring.SeriesStats{Now: &now, Avg: &avg, Max: &mx, Gaps: 1}}
	got := summarizeInspectSeries(monitoring.KindCPU, foundation.OK, res)
	if got.Points != 2 || got.LastAt != 180 || *got.Now != now || *got.Max != mx || got.Gaps != 1 || got.Code != "OK" || !got.Supported {
		t.Fatalf("summary: %+v", got)
	}
	unsupported := summarizeInspectSeries(monitoring.KindAPSignal, foundation.OK,
		&monitoring.SeriesResult{UnsupportedReason: "Esta versão/família ainda não é lida continuamente"})
	if unsupported.Supported || unsupported.UnsupportedReason == "" || unsupported.Now != nil {
		t.Fatalf("unsupported: %+v", unsupported)
	}
	if failed := summarizeInspectSeries(monitoring.KindVolt, foundation.Unavailable, nil); failed.Code != string(foundation.Unavailable) {
		t.Fatalf("failure code lost: %+v", failed)
	}
}

func TestInspectTunnelCountsExplainEverySessionWithoutIdentity(t *testing.T) {
	report := &InspectReadReport{Counts: map[string]int{}}
	addInspectTunnelCounts(report, []equipment.PPRow{
		{Login: "fixture-a", Context: &equipment.PPContext{Association: "associated"}},
		{Login: "fixture-b", TunnelReason: equipment.PPTunnelUptimeUnconfirmed, CatalogProfile: "plano-fixture"},
		{Login: "fixture-c", TunnelReason: equipment.PPTunnelUptimeUnconfirmed},
		{Login: "fixture-d"},
	})
	want := map[string]int{"tunnel_associated": 1, "tunnel_uptime_unconfirmed": 2, "tunnel_unknown": 1, "catalog_profile": 1}
	for key, n := range want {
		if report.Counts[key] != n {
			t.Fatalf("%s=%d, want %d (%v)", key, report.Counts[key], n, report.Counts)
		}
	}
	if len(report.Counts) != len(want) || len(report.Items) != 0 {
		t.Fatalf("counts must not carry identity: %v %v", report.Counts, report.Items)
	}
}

func TestInspectorRelayAllowsOnlyTheStoredSeriesRead(t *testing.T) {
	if !relayInspectorRead(Request{Op: "monitoring.series"}) {
		t.Fatal("the inspector monitoring read is refused by the collector relay")
	}
	for _, op := range []string{"monitoring.log-analysis", "monitoring.ap-capacity", "inventory.update"} {
		if relayInspectorRead(Request{Op: op}) {
			t.Fatalf("%s widened the inspector relay surface", op)
		}
	}
}
