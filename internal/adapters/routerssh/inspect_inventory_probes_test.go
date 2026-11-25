package routerssh

import (
	"strings"
	"testing"
)

func TestInventoryProbesSelectOnlyKnownReads(t *testing.T) {
	for _, name := range []string{"radius-servers", "snmp-settings", "users", "wireless-ports", "ipv4-pool-counts"} {
		command, sampled := inspectCommand(name)
		if !sampled || !strings.Contains(command, " print") {
			t.Errorf("%s does not select a fixed print", name)
		}
		for _, forbidden := range []string{"secret", "community", "password", "pre-shared-key", "follow", "check-for-updates"} {
			if strings.Contains(command, forbidden) {
				t.Errorf("%s requests %s", name, forbidden)
			}
		}
	}
	if IsInspectProbe("radius-servers; /system package check-for-updates") || IsInspectProbe("/user print") {
		t.Fatal("unlisted commands must be rejected")
	}
}
