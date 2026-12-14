package deviceparse

import (
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestAccessListProjectionSeparatesMissingCaptureFromEmptyList(t *testing.T) {
	rows, code := ParseAccessList("INFRANET-ACL\r\nINFRANET-ACL-END\r\n", true)
	if code != equipment.OK || len(rows) != 0 {
		t.Fatalf("valid empty list returned %d rows (%s)", len(rows), code)
	}
	if _, code := ParseAccessList("INFRANET-ACL\r\n", true); code != equipment.Partial {
		t.Fatalf("interrupted output looked like an empty list (%s)", code)
	}
}

func TestAccessListProjectionKeepsLegacyAndWiFiActions(t *testing.T) {
	const fixtureHead = "INFRANET-ACL\r\nACL\tfalse\t02:00:5E:00:00:01\twlan1\t-80..120\t"
	const fixtureTail = "\tfixture\r\nINFRANET-ACL-END\r\n"
	for _, tc := range []struct {
		name, properties, auth string
		legacy                 bool
	}{
		{"legacy", "true\tfalse", "yes", true},
		{"wifi", "query-radius\ttrue", "query-radius", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, code := ParseAccessList(fixtureHead+tc.properties+fixtureTail, tc.legacy)
			if code != equipment.OK || len(rows) != 1 {
				t.Fatalf("expected a projected rule, got %d (%s)", len(rows), code)
			}
			fields := rows[0].Conc.Fields
			if fields["authentication"] != tc.auth || fields["forwarding"] != "no" || fields["comment"] != "fixture" {
				t.Fatalf("action and forwarding did not survive the projection: %v", fields)
			}
		})
	}
	command := AccessListCommand("/interface wifi access-list", false)
	if strings.Contains(command, "passphrase") || !strings.Contains(command, "access-list print as-value") {
		t.Fatal("WiFi command must emit only allowlisted fields")
	}
}
