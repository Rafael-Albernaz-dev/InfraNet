package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"os"
	"strings"
	"testing"
)

type ignoredMonitorCase struct {
	name, oldText, newText, wantField, absentMetric, keptMetric string
	wantPower                                                   bool
}

func TestRouterOSQuotedEscapesAndInvalidUTF8Fallback(t *testing.T) {
	raw, err := os.ReadFile("testdata/l07_ap_v6_p02_real.txt")
	if err != nil {
		t.Fatal(err)
	}
	base := string(raw)

	cases := []struct {
		name, replacement, want string
		checkNext               bool
	}{
		{"utf8_accent_and_trailing_space", `radio-name="Concei\C3\A7\C3\A3o "`, "Conceição ", false},
		{"literal_quotes_and_backslash", `radio-name="ap\"1\\lab"`, `ap"1\lab`, false},
		{"invalid_utf8_keeps_raw_field", `radio-name="cliente\FF01"`, `cliente\FF01`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := strings.Replace(base, `radio-name="cliente06-a\C3\A7\C3\A3o"`, tc.replacement, 1)
			ap, code := ParseRadioAP(mutated)
			if code != equipment.OK || ap == nil || len(ap.Clients) != 16 {
				t.Fatalf("AP failed: code=%s ap=%+v", code, ap)
			}
			if ap.Clients[5].Name != tc.want {
				t.Fatalf("got %q want %q", ap.Clients[5].Name, tc.want)
			}
			if tc.checkNext && ap.Clients[6].Name != "cliente07" {
				t.Fatalf("subsequent client lost: %q", ap.Clients[6].Name)
			}
		})
	}
}

func TestOptionalMonitorMetricsIgnoredPerInterface(t *testing.T) {
	raw, err := os.ReadFile("testdata/l07_ap_v6_real.txt")
	if err != nil {
		t.Fatal(err)
	}
	base := string(raw)
	cases := []ignoredMonitorCase{
		{"invalid_power_on_wlan1", "6Mbps:27(27/30)", "6Mbps:99(27/30)", "current-tx-powers", "", "noise", false},
		{"invalid_noise_on_wlan1", "noise-floor: -107dBm", "noise-floor: -999dBm", "noise-floor", "noise", "ccq", true},
		{"invalid_ccq_on_wlan1", "overall-tx-ccq: 100%", "overall-tx-ccq: 250%", "overall-tx-ccq", "ccq", "noise", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := strings.Replace(base, tc.oldText, tc.newText, 1)
			if mutated == base {
				t.Fatalf("mutation not applied: %s", tc.oldText)
			}
			ap, ignored, code := ParseRadioAPWithIgnored(mutated)
			assertIgnoredMonitorCase(t, ap, ignored.Monitor, code, tc)
		})
	}
}

type ignoredClientCase struct {
	name, oldText, newText, wantField, wantShape, absentMetric, keptMetric string
}

func TestClientMetricsIgnoredOnlyForAffectedClient(t *testing.T) {
	raw, err := os.ReadFile("testdata/l07_ap_v6_real.txt")
	if err != nil {
		t.Fatal(err)
	}
	base := string(raw)
	for _, tc := range []ignoredClientCase{
		{"negative_snr", "signal-to-noise=41dB", "signal-to-noise=-3dB", "signal-to-noise", "-9dB", "snr", "signal"},
		{"out_of_format", "signal-strength=-66dBm@6Mbps", `signal-strength="N/A"`, "signal-strength", "N/A", "signal", "snr"},
		{"out_of_range_ccq", "tx-ccq=100%", "tx-ccq=250%", "tx-ccq", "999%", "ccq_tx", "signal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mutated := strings.Replace(base, tc.oldText, tc.newText, 1)
			if mutated == base {
				t.Fatalf("mutation absent: %s", tc.oldText)
			}
			ap, ignored, code := ParseRadioAPWithIgnored(mutated)
			assertIgnoredClientCase(t, ap, ignored.Clients, code, tc)
		})
	}
}

func assertIgnoredClientCase(
	t *testing.T, ap *equipment.RadioReading, got []IgnoredClientMetric, code equipment.Code,
	tc ignoredClientCase,
) {
	t.Helper()
	if code != equipment.OK || ap == nil || len(ap.Clients) != 6 {
		t.Fatalf("expected OK with 6 clients, got code=%s ap=%+v", code, ap)
	}
	if ap.Interfaces[0].Clients == nil || *ap.Interfaces[0].Clients != 1 {
		t.Fatalf("interface client count lost: %+v", ap.Interfaces[0].Clients)
	}
	if len(got) != 1 || got[0].Interface != "Virtual-p03" || got[0].Field != tc.wantField || got[0].Shape != tc.wantShape {
		t.Fatalf("unexpected ignored clients: %+v (want field=%s shape=%s)", got, tc.wantField, tc.wantShape)
	}
	if hasInterfaceMetric(ap.Clients[0].Metrics, tc.absentMetric) {
		t.Fatalf("expected metric %s omitted on client 0: %+v", tc.absentMetric, ap.Clients[0].Metrics)
	}
	if !hasInterfaceMetric(ap.Clients[0].Metrics, tc.keptMetric) {
		t.Fatalf("expected metric %s kept on client 0: %+v", tc.keptMetric, ap.Clients[0].Metrics)
	}
	if !hasInterfaceMetric(ap.Clients[1].Metrics, tc.absentMetric) {
		t.Fatalf("expected metric %s preserved on client 1: %+v", tc.absentMetric, ap.Clients[1].Metrics)
	}
}

func assertIgnoredMonitorCase(
	t *testing.T, ap *equipment.RadioReading, ignored []IgnoredMonitorMetric, code equipment.Code,
	tc ignoredMonitorCase,
) {
	t.Helper()
	if code != equipment.OK || ap == nil || len(ap.Interfaces) != 2 || len(ap.Clients) != 6 {
		t.Fatalf("expected OK reading, got code=%s ap=%+v", code, ap)
	}
	if len(ignored) != 1 || ignored[0].Interface != "wlan1" || ignored[0].Field != tc.wantField {
		t.Fatalf("unexpected ignored list: %+v", ignored)
	}
	if ap.Interfaces[0].Clients == nil || *ap.Interfaces[0].Clients != 1 {
		t.Fatalf("virtual interface clients lost: %+v", ap.Interfaces[0].Clients)
	}
	wlan1 := ap.Interfaces[1]
	if (len(wlan1.PowerMetrics) > 0) != tc.wantPower {
		t.Fatalf("power metrics count=%d wantPresent=%v", len(wlan1.PowerMetrics), tc.wantPower)
	}
	if tc.absentMetric != "" && hasInterfaceMetric(wlan1.Metrics, tc.absentMetric) {
		t.Fatalf("expected absent metric %s, got %+v", tc.absentMetric, wlan1.Metrics)
	}
	if !hasInterfaceMetric(wlan1.Metrics, tc.keptMetric) {
		t.Fatalf("expected kept metric %s, got %+v", tc.keptMetric, wlan1.Metrics)
	}
}

func hasInterfaceMetric(metrics []equipment.RadioMetric, name string) bool {
	for _, m := range metrics {
		if m.Name == name {
			return true
		}
	}
	return false
}
