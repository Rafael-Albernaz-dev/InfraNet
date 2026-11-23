package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"math"
	"os"
	"strings"
	"testing"
)

func TestStandaloneStationGoldenV6(t *testing.T) {
	b, e := os.ReadFile("testdata/l07_avulso_station_v6.txt")
	if e != nil {
		t.Fatal(e)
	}
	r, c := ParseRadioStationV6(string(b))
	if c != equipment.OK {
		t.Fatalf("golden estação v6 recusado: %s", c)
	}
	if r.Version != "6.49.18 (long-term)" ||
		r.Model != "RBLHG-5HPnD" ||
		r.WirelessMAC != "02:00:00:00:20:01" ||
		r.APBSSID != "02:00:00:00:20:02" {
		t.Fatalf("identificação incorreta: %+v", r)
	}
	if r.Mode != "station-bridge" || r.WirelessProtocol != "nv2-nstreme-802.11" {
		t.Fatalf("modo/protocolo: %+v", r)
	}
	if len(r.Interfaces) != 1 || r.Interfaces[0].SSID != "LAB-SSID" {
		t.Fatal("expected the station SSID from the interface")
	}
	want := map[string]float64{
		"cpu": 5, "memory": (64 - 38.1) * 100 / 64,
		"chain0": -81, "chain1": -85, "snr": 40, "ccq_tx": 64, "ccq_rx": 55, "rate_tx": 28.8, "rate_rx": 30,
	}
	for _, m := range r.Metrics {
		if v, ok := want[m.Name]; ok && math.Abs(m.Value-v) < 1e-9 {
			delete(want, m.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("métricas ausentes ou incorretas: %v", want)
	}
	assertEmptyRadioHealth(t, r.Metrics)
}

func TestStandaloneStationProjectsObservedMonitorNoise(t *testing.T) {
	base := readRadioGolden(t, "l07_avulso_station_v6.txt")
	fixture := strings.Replace(base, "L07-AVULSO-DONE", radioStationMonitorMarker+"\nnoise-floor: -100dBm\nL07-AVULSO-DONE", 1)
	reading, code := ParseRadioStationV6(fixture)
	if code != equipment.OK {
		t.Fatal(code)
	}
	for _, metric := range reading.Interfaces[0].Metrics {
		if metric.Name == "noise" && metric.Value == -100 && metric.Unit == "dBm" {
			return
		}
	}
	t.Fatal("expected observed station noise from the monitor")
}
