package radioparse

import (
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestRegistrationFiltersOutStationPeersAndRetainsClientMetrics(t *testing.T) {
	wire := `L07-INTERFACES
 0 R name="wlan1" mode=ap-bridge mac-address=02:00:00:00:00:01
 1 R name="wlan2" mode=station mac-address=02:00:00:00:00:02
L07-CLIENTS
 0 interface=wlan1 mac-address=02:00:00:00:00:03 signal-strength=-61dBm uptime=1h2m
 1 interface=wlan2 mac-address=02:00:00:00:00:04
L07-DONE`
	result, code := ParseRadioRegistration(wire)
	if code != equipment.OK || result.Perspective != "AP" || len(result.Clients) != 1 {
		t.Fatalf("invalid AP Registration: %s", code)
	}
	if c := result.Clients[0]; c.Interface != "wlan1" || c.BSSID != "02:00:00:00:00:01" || c.Uptime != "1h2m" || len(c.Metrics) != 1 {
		t.Fatalf("incomplete AP client: %+v", c)
	}
	result, code = ParseRadioRegistration(strings.Replace(wire, "mode=ap-bridge", "mode=station-wds", 1))
	if code != equipment.APRegistrationStationMode || result != nil {
		t.Fatal("interpreted a station as an AP")
	}
}
