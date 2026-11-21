package deviceparse

import (
	"os"
	"strings"
	"testing"
)

func TestOperationalVoltageMatchesRouterOSHealthProjection(t *testing.T) {
	for _, tc := range []struct {
		sample, version string
		volts           float64
	}{
		{"access_health_31.txt", "6.49.18", 0},
		{"access_health_p02.txt", "6.49.10", 25.2},
		{"access_health_7.txt", "7.0", 27.7},
	} {
		t.Run(tc.sample, func(t *testing.T) {
			body, err := os.ReadFile("testdata/" + tc.sample)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(body), "\n") {
				raw, found := strings.CutPrefix(line, "R\tvoltage\t")
				if !found {
					continue
				}
				voltage := operationalVoltage(raw, tc.version)
				if (voltage == nil && tc.volts != 0) || (voltage != nil && (tc.volts == 0 || *voltage != tc.volts)) {
					t.Fatalf("voltage from %q = %v, want %v", raw, voltage, tc.volts)
				}
				return
			}
			if tc.volts != 0 {
				t.Fatal("golden lacks voltage")
			}
		})
	}
}
