package radioparse

import (
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"strings"
	"testing"
)

func TestAirOSLANFromExistingStatus(t *testing.T) {
	raw := readRadioGolden(t, "l07_airos_xm_real.txt")
	cases := [][2]string{
		{"100Mbps-Full", "100 Mbps full"},
		{"10Mbps-Half", "10 Mbps half"},
		{"1000Mbps-Full", "1000 Mbps full"},
		{"unknown", ""}, {"", ""},
	}
	for _, pair := range cases {
		r, code := ParseRadioAirOS(strings.Replace(raw, "lanSpeed=100Mbps-Full", "lanSpeed="+pair[0], 1))
		if code != equipment.OK {
			t.Fatal(code)
		}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var value struct {
			LAN string `json:"lan"`
		}
		if err = json.Unmarshal(data, &value); err != nil || value.LAN != pair[1] {
			t.Fatalf("LAN = %q, expected %q: %v", value.LAN, pair[1], err)
		}
	}
}

func TestInspectAirOSLANOnlyExposesKnownValues(t *testing.T) {
	for _, value := range []string{"100Mbps-Full", "10Mbps-Half", "1000Mbps-Full"} {
		if !strings.Contains(AnonymizeInspectProbe("status", "lanSpeed="+value), "lanSpeed="+value) {
			t.Fatalf("missing %s", value)
		}
	}
	if strings.Contains(AnonymizeInspectProbe("status", "lanSpeed=100Mbps-Full-private"), "private") {
		t.Fatal("unexpected value exposed")
	}
}
