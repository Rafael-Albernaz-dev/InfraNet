package routerssh

import (
	"context"
	"log"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func (a Adapter) readConcentrator(
	ctx context.Context, options ppReadOptions, check func() equipment.Code,
) (result *equipment.PPReadResult, code equipment.Code) {
	scope := options.scope
	if !allowsConcentratorRead(options.device, scope) {
		return nil, equipment.RadioCodeUnsupported
	}
	origin := time.Now()
	log.Printf("concentrator read start scope=%s", scope)
	defer func() {
		bytes := 0
		if result != nil {
			bytes = result.Cost.Bytes
		}
		log.Printf("concentrator read end scope=%s code=%s elapsed_ms=%d bytes=%d", scope, code, time.Since(origin).Milliseconds(), bytes)
	}()
	conn, code := a.openPPConnection(ctx, options.device, options.user, options.secret, check, equipment.QueryBudget)
	options.secret = ""
	if code != equipment.OK {
		return nil, code
	}
	defer conn.close()
	if scope == equipment.APAccessList {
		return collectAPAccessList(conn, options.device, origin)
	}
	if scope == equipment.ConcSummary {
		return collectSummaryResources(ctx, conn, options.device.Address, origin)
	}
	if scope == equipment.ConcServices {
		return collectConcentratorServices(conn, options.device.Result, origin)
	}
	if isFirewallCounterScope(scope) {
		return a.collectFirewall(conn, options.device, scope, origin)
	}
	if scope == equipment.ConcAddressListPage {
		result := newConcentratorRead(scope, "", origin)
		if code := readAddressListPage(conn, options.target, result); code != equipment.OK {
			return nil, code
		}
		return finishConcentratorRead(conn, result, origin)
	}
	return a.collectConcentrator(conn, options.device, scope, origin)
}

func allowsConcentratorRead(device equipment.Device, scope string) bool {
	if device.Transport != equipment.TransportSSH {
		return false
	}
	if scope == equipment.APAccessList {
		return device.Role == equipment.RoleAP
	}
	if device.Role == equipment.RoleEdge {
		return scope == equipment.ConcHealth || scope == equipment.ConcSummary
	}
	if scope != equipment.ConcSummary {
		return device.Role == equipment.RoleConcentrator ||
			allowsAPRouterOSRead(device, scope)
	}
	switch device.Role {
	case equipment.RoleAP, equipment.RoleCPE, equipment.RolePTP, equipment.RoleStation:
		return false
	default:
		return true
	}
}

func allowsAPRouterOSRead(device equipment.Device, scope string) bool {
	if device.Role != equipment.RoleAP || !equipment.AllowsAPSystemRead(scope) {
		return false
	}
	if device.RadioSummary != nil {
		return device.RadioSummary.Family == equipment.RadioRouterOSWirelessV6
	}
	return device.Result != nil &&
		(device.Result.Family == equipment.RouterFamilyV6 || device.Result.Family == equipment.RouterFamilyV7)
}

func (a Adapter) collectConcentrator(
	conn *ppConnection, device equipment.Device, scope string, origin time.Time,
) (*equipment.PPReadResult, equipment.Code) {
	version := ""
	if concentratorNeedsVersion(scope) {
		raw, code := conn.run(deviceparse.ConcVersionCommand)
		if code != equipment.OK {
			return nil, code
		}
		version = strings.TrimSpace(raw)
		if !strings.HasPrefix(version, "6.") && !strings.HasPrefix(version, "7.") {
			return nil, equipment.RadioCodeUnsupported
		}
	}
	major := ""
	if version != "" {
		major = "v" + version[:1]
	}
	result := newConcentratorRead(scope, version, origin)
	if code := collectSelectedConcentratorRead(conn, result, major); code != equipment.OK {
		return nil, code
	}
	if code := a.supplementConcentratorRead(conn, device, result); code != equipment.OK {
		return nil, code
	}
	return finishConcentratorRead(conn, result, origin)
}

func (a Adapter) supplementConcentratorRead(
	conn *ppConnection, device equipment.Device, result *equipment.PPReadResult,
) equipment.Code {
	switch result.Scope {
	case equipment.ConcPhysical:
		a.Registry.observeEthernetPoE(device, result.Rows)
	case equipment.ConcHardware:
		readRebootReason(conn, result)
	case equipment.ConcHealth:
		if a.Registry.hasEthernetPoE(device) {
			return readPoESensors(conn, result)
		}
	}
	return equipment.OK
}

func collectSelectedConcentratorRead(conn *ppConnection, result *equipment.PPReadResult, major string) equipment.Code {
	if result.Scope == equipment.ConcAddressLists {
		return readAddressListSummary(conn, major, result)
	}
	return collectConcentratorInventory(conn, result, major)
}

func concentratorNeedsVersion(scope string) bool {
	switch scope {
	case equipment.ConcRoutes, equipment.ConcHealth, equipment.ConcRadius, equipment.ConcClock,
		equipment.ConcRadiusConfig, equipment.ConcHistory, equipment.ConcAddressLists:
		return true
	default:
		return false
	}
}

func newConcentratorRead(scope, version string, origin time.Time) *equipment.PPReadResult {
	return &equipment.PPReadResult{Scope: scope, Version: version, Started: equipment.PPTime(origin), Rows: []equipment.PPReadRow{}}
}

func collectConcentratorServices(
	conn *ppConnection, observation *equipment.Observation, origin time.Time,
) (*equipment.PPReadResult, equipment.Code) {
	command, version := deviceparse.ConcServicesCommand, ""
	if observation != nil && observation.Family == equipment.RouterFamilyV7 {
		command, version = deviceparse.ConcServicesFieldsCommand, observation.Version
	}
	raw, code := conn.run(command)
	if code != equipment.OK {
		return nil, code
	}
	if field := deviceparse.ConcServicesUnavailableField(raw); field != "" {
		log.Printf("concentrator services unavailable field=%s", field)
		return nil, equipment.Partial
	}
	rows, code := deviceparse.ParseConcServices(raw, time.Now())
	if code != equipment.OK {
		return nil, code
	}
	if command == deviceparse.ConcServicesFieldsCommand {
		deviceparse.NormalizeConcServicesFields(rows)
	}
	return finishConcentratorRead(conn, &equipment.PPReadResult{
		Scope: equipment.ConcServices, Version: version, Started: equipment.PPTime(origin), Rows: rows,
	}, origin)
}

func finishConcentratorRead(
	conn *ppConnection, result *equipment.PPReadResult, origin time.Time,
) (*equipment.PPReadResult, equipment.Code) {
	result.Ended = equipment.PPTime(time.Now())
	result.Duration = time.Since(origin).Nanoseconds()
	result.Cost.Commands, result.Cost.Bytes = conn.metrics()
	return ppMeasureRead(result)
}
