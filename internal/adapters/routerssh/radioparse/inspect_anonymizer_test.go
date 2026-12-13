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

func TestInspectHealthTableKeepsNamedTemperatureAndVoltageReadings(t *testing.T) {
	const raw = "Columns: NAME, VALUE, TYPE\n" +
		"0 temperature 38 C\n1 voltage 25.8 V\n2 confidential 45 V\n"
	got := AnonymizeInspectProbe("health", raw)
	if !strings.Contains(got, "temperature: 38C") || !strings.Contains(got, "voltage: 25.8V") ||
		strings.Contains(got, "confidential") || strings.Contains(got, "45V") {
		t.Fatal("health probe changed the readings or exposed an unclassified row")
	}
}

func TestInspectRadiusPrintKeepsOnlyRowNumbersAndDisabledFlags(t *testing.T) {
	const raw = "Flags: X - disabled\n" +
		"0 X ppp 192.0.2.10 confidential-token\n1 login 192.0.2.12 confidential-token\n"
	got := AnonymizeInspectProbe("radius-flags", raw)
	if got != "0: disabled=true\n1: disabled=false" {
		t.Fatal("RADIUS probe must return only row numbers and flags")
	}
}

func TestInspectConcentratorProbesKeepPublicResourceFieldsAndMaskUserComments(t *testing.T) {
	resource := AnonymizeInspectProbe("resource", "cpu: ARMv7\narchitecture-name: arm\nboard-name: RB4011iGS+\n"+
		"build-time: Apr/19/2024 09:56:07\nwrite-sect-total: 735\npassword: private-canary")
	for _, field := range []string{"cpu: ARMv7", "architecture-name: arm", "board-name: RB4011iGS+",
		"build-time: Apr/19/2024 09:56:07", "write-sect-total: 735"} {
		if !strings.Contains(resource, field) {
			t.Fatalf("public field missing: %s", field)
		}
	}
	users := AnonymizeInventoryProbe("0 X ;;; private-canary\nname=private-canary password=private-canary", "users")
	if !strings.Contains(users, "0 X comment=[anonimizado]") || strings.Contains(users+resource, "private-canary") {
		t.Fatal("user comments must retain only their presence, and confidential values must be removed")
	}
}

func TestPPPProbeRetainsPresentIPv6AndMasksValues(t *testing.T) {
	raw := "0 name=assinante-fixture address=192.0.2.7 caller-id=AA:BB:CC:DD:EE:42 " +
		"ipv6-address=2001:db8::7 delegated-ipv6-prefix=2001:db8:feed::/56 ipv6-prefix=\"\"\n" +
		"1 comment=\"site privado local-ipv6-address=2001:db8::12\" service=pppoe"
	for _, got := range []string{AnonymizeInspectProbe("ppp-active", raw), AnonymizeInspectProbe("", raw)} {
		for _, field := range []string{"ipv6-address", "delegated-ipv6-prefix", "ipv6-prefix"} {
			if !strings.Contains(got, field+"=[anonimizado]") {
				t.Errorf("lost field presence: %s", field)
			}
		}
		for _, value := range []string{"2001:db8", "assinante-fixture", "192.0.2.7", "AA:BB:CC:DD:EE:42", "local-ipv6-address"} {
			if strings.Contains(got, value) {
				t.Errorf("raw value or field imitated by a value leaked: %s", value)
			}
		}
	}
}
