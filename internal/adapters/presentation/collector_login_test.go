package presentation

import (
	"testing"

	"infradesktop/internal/adapters/ipc"
)

func TestCollectorLoginRoutesOnlyToPreviouslySelectedDestination(t *testing.T) {
	cfg := collectorConfiguration{
		Servers: map[string]ipc.DesktopCollector{
			"office": {User: "admin"}, "warehouse": {User: "ADMIN"},
		},
		Companies: map[string]ipc.DesktopCollectorCompany{
			"off": {Name: "Office", Collector: "office"},
			"wh":  {Name: "Warehouse", Collector: "warehouse"},
		},
	}
	for _, tc := range []struct {
		name      string
		company   string
		collector string
		local     bool
		want      string
	}{
		{"no selection", "", "", true, ""},
		{"remote", "wh", "warehouse", true, "warehouse"},
		{"local", "local-company", "", true, localLoginTarget},
		{"inconsistent selection", "off", "warehouse", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg.SelectedCompany, cfg.ActiveCollector, cfg.OnServer = tc.company, tc.collector, tc.collector != ""
			got, chosen := collectorLoginTarget(cfg, tc.local)
			if got != tc.want || chosen != (tc.want != "") {
				t.Fatalf("login selected %q, want %q", got, tc.want)
			}
		})
	}
}
