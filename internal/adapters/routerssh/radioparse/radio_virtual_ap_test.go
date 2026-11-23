package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"strings"
	"testing"
)

func TestStandaloneVirtualAPRoutingAndStationMixedRejection(t *testing.T) {
	t.Run("virtual_on", func(t *testing.T) {
		raw := readRadioGolden(t, "l07_avulso_ap_virtual_on_real.txt")
		assertStandaloneRoutesToAP(t, raw, "ap-bridge", "802.11")
	})
	t.Run("virtual_off", func(t *testing.T) {
		raw := readRadioGolden(t, "l07_avulso_ap_virtual_off_real.txt")
		assertStandaloneRoutesToAP(t, raw, "ap-bridge", "802.11")
	})
	t.Run("station_keeps_station_path", func(t *testing.T) {
		raw := readRadioGolden(t, "l07_avulso_station_v6.txt")
		if RadioStandaloneAPMode(raw) {
			t.Fatal("single station must not route to AP")
		}
		if r, c := ParseRadioStationV6(raw); c != equipment.OK || r == nil {
			t.Fatalf("expected OK station reading, got code=%s reading=%+v", c, r)
		}
	})
	t.Run("station_plus_ap_returns_interface_count", func(t *testing.T) {
		raw := readRadioGolden(t, "l07_avulso_station_v6.txt")
		extra := " 1  R name=\"wlan2\" mtu=1500 l2mtu=1600 mac-address=02:00:00:00:20:09 " +
			"arp=enabled interface-type=virtual master-interface=wlan1 mode=ap-bridge ssid=\"LAB-AP\"\n\nL07-AVULSO-REGISTRATION"
		mixed := strings.Replace(raw, "\nL07-AVULSO-REGISTRATION", "\n"+extra, 1)
		if RadioStandaloneAPMode(mixed) {
			t.Fatal("station + AP must not route to AP")
		}
		r, c := ParseRadioStationV6(mixed)
		if c != equipment.Partial || r == nil || r.Failure == nil || r.Failure.Reason != "interface-count" {
			t.Fatalf("expected PARTIAL/interface-count, got code=%s reading=%+v", c, r)
		}
	})
	t.Run("double_station_returns_interface_count", func(t *testing.T) {
		raw := readRadioGolden(t, "l07_avulso_station_v6.txt")
		extra := " 1  R name=\"wlan2\" mtu=1500 l2mtu=1600 mac-address=02:00:00:00:20:09 mode=station-bridge\n\nL07-AVULSO-REGISTRATION"
		both := strings.Replace(raw, "\nL07-AVULSO-REGISTRATION", "\n"+extra, 1)
		r, c := ParseRadioStationV6(both)
		if c != equipment.Partial || r == nil || r.Failure == nil || r.Failure.Reason != "interface-count" {
			t.Fatalf("expected PARTIAL/interface-count, got code=%s reading=%+v", c, r)
		}
	})
}

func TestStandaloneAPRoutesWhenStationMonitorSectionIsEmpty(t *testing.T) {
	raw := readRadioGolden(t, "l07_avulso_ap_virtual_off_real.txt")
	raw = strings.Replace(raw, "\nL07-AVULSO-DONE", "\nL07-AVULSO-MONITOR\nL07-AVULSO-DONE", 1)
	assertStandaloneRoutesToAP(t, raw, "ap-bridge", "802.11")
}

func TestParseRadioAPIgnoresDisabledVirtualInterfaceAndMonitor(t *testing.T) {
	base := readRadioGolden(t, "l07_ap_v6_real.txt")
	disabledIface := strings.Replace(base, " 0  R name=\"Virtual-p03\"", " 0 X  name=\"Virtual-p03\"", 1)
	oldMonitor := strings.Join([]string{
		"L07-INTERFACE=Virtual-p03",
		"                 status: running-ap",
		"      wireless-protocol: 802.11",
		"     registered-clients: 1",
		"  authenticated-clients: 1",
		"            wmm-enabled: yes",
		"    notify-external-fdb: no",
	}, "\n")
	disabledMon := strings.Replace(disabledIface, oldMonitor, "L07-INTERFACE=Virtual-p03\n                 status: disabled", 1)

	reading, ignored, code := ParseRadioAPWithIgnored(disabledMon)
	if code != equipment.OK || reading == nil {
		t.Fatalf("expected OK with disabled virtual AP, got code=%s reading=%+v", code, reading)
	}
	if len(reading.Interfaces) != 1 || reading.Interfaces[0].Name != "wlan1" {
		t.Fatalf("expected only active wlan1 interface, got %+v", reading.Interfaces)
	}
	if len(reading.Clients) != 5 {
		t.Fatalf("expected 5 clients on wlan1 without disabled virtual client, got %d", len(reading.Clients))
	}
	if len(ignored.Monitor) != 0 || len(ignored.Clients) != 0 {
		t.Fatalf("did not expect ignored metrics from disabled interface, got %+v", ignored)
	}

	emptyMon := strings.Replace(disabledIface, oldMonitor+"\n", "L07-INTERFACE=Virtual-p03\n", 1)
	if reading, code := ParseRadioAP(emptyMon); code != equipment.OK || len(reading.Interfaces) != 1 || len(reading.Clients) != 5 {
		t.Fatalf("expected OK with empty disabled monitor block, got code=%s reading=%+v", code, reading)
	}

	allDisabled := strings.Replace(disabledMon, " 1  R name=\"wlan1\"", " 1 X  name=\"wlan1\"", 1)
	if r, c := ParseRadioAP(allDisabled); c != equipment.Partial || r == nil || r.Failure == nil || r.Failure.Reason != "interface-count" {
		t.Fatalf("expected PARTIAL/interface-count when all interfaces disabled, got code=%s reading=%+v", c, r)
	}
}

func assertStandaloneRoutesToAP(t *testing.T, raw, wantMode, wantProto string) {
	t.Helper()
	r, c := ParseRadioStationV6(raw)
	if c != equipment.RadioCodeUnsupported || r != nil {
		t.Fatalf("expected RadioCodeUnsupported for standalone AP routing, got code=%s reading=%+v", c, r)
	}
	if !RadioStandaloneAPMode(raw) {
		t.Fatal("expected RadioStandaloneAPMode=true")
	}
	w := RadioStandaloneWireless(raw)
	if w["mode"] != wantMode || w["wireless-protocol"] != wantProto {
		t.Fatalf("unexpected selected wireless row: %+v", w)
	}
}

func TestParseRadioAPWithRealVirtualInterfaces(t *testing.T) {
	cases := []struct {
		fixture    string
		interfaces int
		clients    int
	}{
		{"l07_ap_v6_virtual_off_real.txt", 1, 3},
		{"l07_ap_v6_virtual_on_real.txt", 2, 7},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			reading, ignored, code := ParseRadioAPWithIgnored(readRadioGolden(t, tc.fixture))
			if code != equipment.OK || reading == nil {
				t.Fatalf("expected OK AP reading, got code=%s", code)
			}
			if len(reading.Interfaces) != tc.interfaces || len(reading.Clients) != tc.clients {
				t.Fatalf("got %d interfaces and %d clients, want %d and %d",
					len(reading.Interfaces), len(reading.Clients), tc.interfaces, tc.clients)
			}
			if tc.fixture == "l07_ap_v6_virtual_off_real.txt" {
				if len(ignored.Clients) != 0 || len(ignored.Monitor) != 0 {
					t.Fatalf("expected no ignored metrics for 101%%/102%% tx-ccq, got %+v", ignored)
				}
				assertClientMetricValue(t, reading.Clients[0].Metrics, "ccq_tx", 102)
				assertClientMetricValue(t, reading.Clients[1].Metrics, "ccq_tx", 101)
			}
		})
	}
}

func assertClientMetricValue(t *testing.T, metrics []equipment.RadioMetric, name string, want float64) {
	t.Helper()
	for _, m := range metrics {
		if m.Name == name {
			if m.Value != want {
				t.Fatalf("metric %s = %v, want %v", name, m.Value, want)
			}
			return
		}
	}
	t.Fatalf("missing metric %s in %+v", name, metrics)
}

func TestRouterOSCPUPercentStillBoundedAt100(t *testing.T) {
	raw := strings.Replace(readRadioGolden(t, "l07_airos_xm_real.txt"), "cpuUsage=1.0", "cpuUsage=150", 1)
	if _, c := ParseRadioAirOS(raw); c != equipment.Partial {
		t.Fatalf("expected cpuUsage=150 to be rejected, got %s", c)
	}
}
