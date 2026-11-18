package radioparse

import (
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"os"
	"strings"
	"testing"
)

func TestRadioPartialReasons(t *testing.T) {
	b, e := os.ReadFile("testdata/l07_ap_v6_real.txt")
	if e != nil {
		t.Fatal(e)
	}
	raw := string(b)
	cases := []struct{ name, old, new, reason string }{
		{"start", "L07-CPU-BEFORE", "missing", "markers"},
		{"end", "L07-DONE", "missing", "markers"},
		{"cpu", "cpu-load: 6%", "cpu-load: invalid", "cpu"},
		{"identity", "02:00:00:00:10:06", "invalid", "interface-identity"},
		{"monitor-count", "L07-INTERFACE=Virtual-p03", "wrong=Virtual-p03", "monitor-count"},
		{"status", "running-ap", "stopped", "monitor-status"},
		{"registered", "registered-clients: 5", "registered-clients: invalid", "client-count"},
		{"client-mac", "mac-address=02:00:00:00:10:03", "mac-address=invalid", "client-identity"},
		{"trailing", "L07-DONE", "L07-DONE\nextra", "markers"},
		{"interface-empty", " 0  R name=", "bad name=", "interface-count"},
		{"interface-name", `name="Virtual-p03"`, `wrong="Virtual-p03"`, "interface-identity"},
		{"interface-duplicate", `name="wlan1"`, `name="Virtual-p03"`, "interface-identity"},
		{"interface-metric", "frequency=5215", "frequency=invalid", "interface-metric"},
		{"monitor-identity", "L07-INTERFACE=wlan1", "L07-INTERFACE=unknown", "monitor-identity"},
		{"client-parse", " 0 interface=Virtual-p03", " 0 interface=Virtual-p03 interface=duplicate", "client-parse"},
		{"master", "master-interface=wlan1", "master-interface=unknown", "master-interface"},
		{"registration-count", "registered-clients: 5", "registered-clients: 0", "registration-count"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := strings.Replace(raw, tc.old, tc.new, 1)
			if bad == raw {
				t.Fatalf("mutation absent: %s", tc.old)
			}
			r, c := ParseRadioAP(bad)
			if c != equipment.Partial {
				t.Fatalf("code=%s", c)
			}
			b, _ := json.Marshal(r)
			var got struct {
				Failure struct {
					Reason string `json:"reason"`
					Bytes  int    `json:"bytes"`
				} `json:"failure"`
			}
			_ = json.Unmarshal(b, &got)
			if got.Failure.Reason != tc.reason || got.Failure.Bytes != len(strings.ReplaceAll(bad, "\r", "")) {
				t.Fatalf("missing structural reason: %s want=%s", b, tc.reason)
			}
		})
	}
}

func TestRadioIdentificationPartialHasReason(t *testing.T) {
	b, e := os.ReadFile("testdata/l07_avulso_station_v6.txt")
	if e != nil {
		t.Fatal(e)
	}
	idText, _, _ := strings.Cut(string(b), "L07-AVULSO-HEALTH")
	idText = strings.ReplaceAll(idText, "L07-AVULSO-RESOURCE", "L07-ID-RESOURCE")
	idText = strings.ReplaceAll(idText, "L07-AVULSO-PACKAGES", "L07-ID-PACKAGES")
	idText = strings.ReplaceAll(idText, "L07-AVULSO-BOARD", "L07-ID-BOARD")
	idText += "L07-ID-DONE\n"

	for _, tc := range []struct{ name, old, new, reason string }{
		{"missing_marker", "L07-ID-DONE", "missing", "markers"},
		{"missing_model", "model: RBLHG-5HPnD", "model: ", "identification"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := strings.Replace(idText, tc.old, tc.new, 1)
			r, supported, c := ParseRadioIdentification(bad)
			if c != equipment.Partial || supported {
				t.Fatalf("got code=%s supported=%v", c, supported)
			}
			if r == nil || r.Failure == nil || r.Failure.Reason != tc.reason || r.Failure.Bytes != len(bad) {
				t.Fatalf("expected failure reason %q, got %+v", tc.reason, r)
			}
		})
	}
}
