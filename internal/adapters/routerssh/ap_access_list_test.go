package routerssh

import (
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func TestAccessListSelectsAvailableRouterOSMenu(t *testing.T) {
	for _, fixture := range []struct{ version, menu string }{
		{"6.49.18", "/interface wireless access-list"},
		{"7.17.2", "/interface wifi access-list"},
		{"7.12.1", "/interface wifiwave2 access-list"},
	} {
		t.Run(fixture.version, func(t *testing.T) {
			var commands int
			conn := &ppConnection{
				metrics: func() (int, int) { return commands, 39 },
				run: func(command string) (string, equipment.Code) {
					commands++
					if command == deviceparse.ConcVersionCommand {
						return fixture.version, equipment.OK
					}
					if strings.Contains(command, fixture.menu+" print as-value") {
						return "INFRANET-ACL\nINFRANET-ACL-END\n", equipment.OK
					}
					return "", equipment.CollectorDefect
				},
			}
			result, code := collectAPAccessList(conn, equipment.Device{Role: equipment.RoleAP}, time.Now())
			if code != equipment.OK || len(result.Rows) != 0 || result.Availability[deviceparse.AccessListRows] != "" {
				t.Fatalf("empty supported menu returned %+v (%s)", result, code)
			}
		})
	}
}

func TestLegacyAccessListUnavailableDoesNotProbeWiFi(t *testing.T) {
	conn := &ppConnection{
		metrics: func() (int, int) { return 2, 41 },
		run: func(command string) (string, equipment.Code) {
			switch {
			case command == deviceparse.ConcVersionCommand:
				return "7.14.3", equipment.OK
			case strings.Contains(command, "/interface wireless access-list print as-value"):
				return "", equipment.CollectorDefect
			default:
				t.Fatalf("unexpected command for legacy driver: %s", command)
				return "", equipment.CollectorDefect
			}
		},
	}
	device := equipment.Device{Role: equipment.RoleAP, RadioSummary: &equipment.RadioSummary{Family: equipment.RadioRouterOSWirelessV6}}
	result, code := collectAPAccessList(conn, device, time.Now())
	if code != equipment.OK || result.Availability[deviceparse.AccessListRows] != string(equipment.RadioCodeUnsupported) {
		t.Fatalf("unavailable legacy menu returned %+v (%s)", result, code)
	}
}

func TestAccessListDoesNotTreatDeniedMenuAsUnsupported(t *testing.T) {
	conn := &ppConnection{run: func(command string) (string, equipment.Code) {
		if command == deviceparse.ConcVersionCommand {
			return "7.17.2", equipment.OK
		}
		return "", equipment.RadioCodeRemotePermissionDenied
	}}
	_, code := collectAPAccessList(conn, equipment.Device{Role: equipment.RoleAP}, time.Now())
	if code != equipment.RadioCodeRemotePermissionDenied {
		t.Fatalf("expected permission denied, got %s", code)
	}
}
