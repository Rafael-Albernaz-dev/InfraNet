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
	if scope == equipment.ConcSummary {
		return collectSummaryResources(ctx, conn, options.device.Address, origin)
	}
	if scope == equipment.ConcServices {
		return collectConcentratorServices(conn, options.device.Result, origin)
	}
	return collectConcentrator(conn, scope, origin)
}

func allowsConcentratorRead(device equipment.Device, scope string) bool {
	if device.Transport != equipment.TransportSSH {
		return false
	}
	if scope != equipment.ConcSummary {
		return device.Role == equipment.RoleConcentrator
	}
	switch device.Role {
	case equipment.RoleAP, equipment.RoleCPE, equipment.RolePTP, equipment.RoleStation:
		return false
	default:
		return true
	}
}

func collectConcentrator(conn *ppConnection, scope string, origin time.Time) (*equipment.PPReadResult, equipment.Code) {
	version := ""
	if scope == equipment.ConcRoutes || scope == equipment.ConcHealth || scope == equipment.ConcRadius ||
		scope == equipment.ConcClock || scope == equipment.ConcRadiusConfig {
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
	result := &equipment.PPReadResult{Scope: scope, Version: version, Started: equipment.PPTime(origin), Rows: []equipment.PPReadRow{}}
	rows, code := runConcentratorCommands(conn, deviceparse.ConcCommandsForScope(scope, major))
	if code != equipment.OK {
		return nil, code
	}
	result.Rows = rows
	return finishConcentratorRead(conn, result, origin)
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

func runConcentratorCommands(conn *ppConnection, commands []deviceparse.ConcentratorCommand) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	for _, command := range commands {
		out, code := conn.run(command.Text)
		if code != equipment.OK {
			return nil, code
		}
		parsed, code := deviceparse.ParseConcentratorOutput(command.Name, out, time.Now())
		out = ""
		if code != equipment.OK {
			log.Printf("concentrator parse command=%s code=%s", command.Name, code)
			return nil, code
		}
		rows = append(rows, parsed...)
	}
	return rows, equipment.OK
}
