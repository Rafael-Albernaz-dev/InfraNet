package radioparse

import (
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestAirOSCPEReadsNetworkModeSeparatelyFromWirelessMode(t *testing.T) {
	capture := readRadioGolden(t, "l07_airos_xm_real.txt")
	for _, mode := range []equipment.CPENetworkMode{equipment.CPENetworkRouter, equipment.CPENetworkBridge} {
		t.Run(string(mode), func(t *testing.T) {
			reading, code := ParseRadioAirOS("cpeNetmode=" + string(mode) + "\n" + capture)
			if code != equipment.OK || reading == nil || reading.NetworkMode != mode {
				t.Fatalf("network mode %q not reported: %+v (%s)", mode, reading, code)
			}
		})
	}
}
