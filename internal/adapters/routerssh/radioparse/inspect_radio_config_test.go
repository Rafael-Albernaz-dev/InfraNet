package radioparse

import (
	"strings"
	"testing"
)

func TestInspectRadioConfigKeepsPublicFieldsAndAliasesNames(t *testing.T) {
	raw := `L07-CFG name="wlan-torre-norte" country="brazil" distance="dynamic" max-station-count="2007" ` +
		`antenna-gain="16" security-profile="perfil-cliente-x" wds-mode="disabled"
L07-CFG name="wlan2" error="yes"`
	got := AnonymizeInspectProbe("wireless-config", raw)
	for _, want := range []string{`country=brazil`, `distance=dynamic`, `max-station-count=2007`,
		`antenna-gain=16`, `wds-mode=disabled`, `security-profile=nome`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	for _, leak := range []string{"torre-norte", "perfil-cliente-x"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaked %q in %q", leak, got)
		}
	}
}

func TestInspectRadioSecurityNeverCarriesKeys(t *testing.T) {
	raw := `L07-SEC name="perfil-ap" mode="dynamic-keys" authentication-types="wpa2-psk;wpa-psk"
 0 name="perfil-ap" mode=dynamic-keys authentication-types=wpa2-psk wpa2-pre-shared-key="segredo-123" ` +
		`wpa-pre-shared-key="segredo-123" static-key-0="abc" supplicant-identity="x"`
	got := AnonymizeInspectProbe("wireless-security", raw)
	if !strings.Contains(got, "authentication-types=wpa2-psk;wpa-psk") || !strings.Contains(got, "mode=dynamic-keys") {
		t.Fatalf("public security fields missing: %q", got)
	}
	for _, leak := range []string{"segredo", "pre-shared", "static-key", "abc", "perfil-ap"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaked %q in %q", leak, got)
		}
	}
}

func TestInspectRadioConfigDropsUnexpectedValues(t *testing.T) {
	got := AnonymizeInspectProbe("wireless-config",
		`L07-CFG country="Brazil; :put x" authentication-types="wpa2-psk segredo" distance="far" wds-mode="other"`)
	for _, leak := range []string{":put", "segredo", "far", "other"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leaked %q in %q", leak, got)
		}
	}
}
