package routerssh

import (
	"strings"
	"testing"
)

func TestRadioConfigProbesAreReadOnlyAndNeverPrintSecurityProfiles(t *testing.T) {
	for _, name := range []string{"wireless-advanced", "wireless-config", "wireless-security"} {
		if !IsInspectProbe(name) {
			t.Fatalf("probe %s missing", name)
		}
		command, _ := inspectCommand(name)
		for _, write := range []string{" set ", " add ", " remove ", " enable ", " disable ", "/export", "key"} {
			if strings.Contains(command, write) {
				t.Fatalf("probe %s contains %q", name, write)
			}
		}
	}
	security, _ := inspectCommand("wireless-security")
	if strings.Contains(security, "print") || !strings.Contains(security, "security-profiles get $p authentication-types") {
		t.Fatalf("security probe must read fields with get only: %s", security)
	}
}
