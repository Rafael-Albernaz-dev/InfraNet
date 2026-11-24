package radioparse

import (
	"os"
	"path/filepath"

	"infradesktop/internal/modules/equipment"
	"strings"
	"testing"
)

func TestInspectProbeKeepsRepeatAliasesAndDropsUnclassifiedText(t *testing.T) {
	const raw = `Banner texto-privado
 0 name="Pessoa de teste" address=203.0.113.7 caller-id=AA:BB:CC:DD:EE:24 password=fixture-secret
 1 user="Pessoa de teste" last-ip=203.0.113.7 mac-address=aa:bb:cc:dd:ee:24
 2 name=Outro address=203.0.113.8 mac-address=AA:BB:CC:DD:EE:25 note=texto-privado
`
	safe := AnonymizeInspectProbe("ppp-active", raw)
	for _, private := range []string{"Pessoa", "Outro", "203.0.113.", "BB:CC", "fixture-secret", "texto-privado"} {
		if strings.Contains(safe, private) {
			t.Errorf("private value left in fixture output: %q", private)
		}
	}
	for _, alias := range []string{"nome01", "198.18.0.2", "02:00:00:00:00:01"} {
		if strings.Count(safe, alias) != 2 {
			t.Errorf("expected a stable pair for %s: %q", alias, safe)
		}
	}
}

func TestProbeGoldenRetainsWirelessParserShape(t *testing.T) {
	for _, test := range []struct {
		name, file string
		parse      func(string) (*equipment.RadioReading, equipment.Code)
	}{
		{"ap-complete", "l07_ap_v6_real.txt", ParseRadioAP},
		{"wom", "l07_wom_iw_real.txt", ParseRadioWOM},
		{"status", "l07_airos_xm_real.txt", ParseRadioAirOS},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", test.file))
			if err != nil {
				t.Fatal(err)
			}
			first, sourceCode := test.parse(string(raw))
			second, goldenCode := test.parse(AnonymizeInspectProbe(test.name, string(raw)))
			if sourceCode != equipment.OK || goldenCode != equipment.OK {
				t.Fatalf("source=%s golden=%s", sourceCode, goldenCode)
			}
			if len(first.Interfaces) != len(second.Interfaces) || len(first.Clients) != len(second.Clients) || len(second.Metrics) == 0 {
				t.Fatal("golden lost parser structure or measurements")
			}
		})
	}
}

func TestPPPoEServerProbeKeepsMRRUAndDropsUnknownText(t *testing.T) {
	raw := "0 service-name=synthetic interface=ether1 mrru=disabled max-mru=1492 comment=private\n" +
		"1 service-name=synthetic interface=ether2 mrru=1600\n" +
		"2 service-name=synthetic interface=ether2 mrru=private"
	got := AnonymizeInspectProbe("pppoe-server", raw)
	if !strings.Contains(got, "mrru=disabled") || !strings.Contains(got, "mrru=1600") ||
		!strings.Contains(got, "max-mru=1492") || strings.Contains(got, "private") {
		t.Fatalf("unexpected sanitized PPPoE fields: %q", got)
	}
}
