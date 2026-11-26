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

func TestOperationalProbeCatalogUsesReadOnlyProjections(t *testing.T) {
	for probe, want := range map[string]string{
		"firewall-filter-stats":  "/ip firewall filter print stats detail without-paging",
		"firewall-nat-stats":     "/ip firewall nat print stats detail without-paging",
		"firewall-mangle-stats":  "/ip firewall mangle print stats detail without-paging",
		"firewall-address-count": "/ip firewall address-list print count-only",
		"dhcp-lease-count":       "/ip dhcp-server lease print count-only",
		"dhcp6-binding-count":    "/ipv6 dhcp-server binding print count-only",
		"ethernet-poe-monitor":   "/interface ethernet poe monitor [find] once",
		"cpu-profile":            "/tool profile duration=5s",
		"system-history":         "/system history print detail without-paging proplist=action,by,policy,time",
		"user-ssh-keys":          "/user ssh-keys print without-paging",
		"user-ssh-private-count": "/user ssh-keys private print count-only",
	} {
		if command, sampled := inspectCommand(probe); !sampled || command != want {
			t.Errorf("%s selected %q instead of the fixed read", probe, command)
		}
	}
	lists, sampled := inspectCommand("firewall-address-lists")
	if !sampled || !strings.Contains(lists, "proplist=list") || !strings.HasSuffix(lists, `:put ($row->"list")}`) {
		t.Fatal("address-list census must emit list identities only")
	}
	for _, probe := range InspectProbeNames() {
		command, _ := inspectCommand(probe)
		for _, verb := range []string{" set ", " add ", " remove ", " enable ", " disable ", " show-sensitive", " follow", " export"} {
			if strings.Contains(command, verb) {
				t.Errorf("%s contains a forbidden operation %q", probe, verb)
			}
		}
	}
}
