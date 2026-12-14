package routerssh

import (
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func collectAPAccessList(conn *ppConnection, device equipment.Device, origin time.Time) (*equipment.PPReadResult, equipment.Code) {
	result := newConcentratorRead(equipment.APAccessList, "", origin)
	result.Availability = map[string]string{"cadence": "10s"}
	if device.RadioSummary != nil && device.RadioSummary.Family != "" &&
		device.RadioSummary.Family != equipment.RadioRouterOSWirelessV6 {
		return unsupportedAccessList(conn, result, origin)
	}
	version, code := conn.run(deviceparse.ConcVersionCommand)
	if code != equipment.OK {
		return nil, code
	}
	result.Version = strings.TrimSpace(version)
	legacyDriver := device.RadioSummary != nil && device.RadioSummary.Family == equipment.RadioRouterOSWirelessV6
	for _, menu := range accessListMenus(result.Version, legacyDriver) {
		legacy := menu == "/interface wireless access-list"
		output, code := conn.run(deviceparse.AccessListCommand(menu, legacy))
		if code == equipment.CollectorDefect {
			continue
		}
		if code != equipment.OK {
			return nil, code
		}
		result.Rows, code = deviceparse.ParseAccessList(output, legacy)
		if code != equipment.OK {
			return nil, code
		}
		return finishConcentratorRead(conn, result, origin)
	}
	return unsupportedAccessList(conn, result, origin)
}

func accessListMenus(version string, legacyDriver bool) []string {
	const legacy = "/interface wireless access-list"
	switch {
	case legacyDriver || strings.HasPrefix(version, "6."):
		return []string{legacy}
	case strings.HasPrefix(version, "7."):
		return []string{"/interface wifi access-list", "/interface wifiwave2 access-list", legacy}
	default:
		return nil
	}
}

func unsupportedAccessList(conn *ppConnection, result *equipment.PPReadResult, origin time.Time) (*equipment.PPReadResult, equipment.Code) {
	result.Availability[deviceparse.AccessListRows] = string(equipment.RadioCodeUnsupported)
	return finishConcentratorRead(conn, result, origin)
}
