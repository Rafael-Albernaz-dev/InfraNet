package deviceparse

import (
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

const servicesMarker = "B1-SERVICES:"

// This script only frames the service reads already supported by the individual collectors.
var ConcServicesCommand = buildConcServicesCommand()

func buildConcServicesCommand() string {
	var script strings.Builder
	for _, name := range concentratorScopes[equipment.ConcServices] {
		script.WriteString(`:put "` + servicesMarker + name + `"; ` + concentratorCommands[name] + "; ")
	}
	return strings.TrimSpace(script.String())
}

func ParseConcServices(raw string, at time.Time) ([]equipment.PPReadRow, equipment.Code) {
	output := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if !strings.HasPrefix(output, servicesMarker) {
		return nil, equipment.Partial
	}
	parts := strings.Split(strings.TrimPrefix(output, servicesMarker), "\n"+servicesMarker)
	names := concentratorScopes[equipment.ConcServices]
	if len(parts) != len(names) {
		return nil, equipment.Partial
	}
	var rows []equipment.PPReadRow
	for i, name := range names {
		tag, section, ok := strings.Cut(parts[i], "\n")
		if !ok || strings.TrimSpace(tag) != name {
			return nil, equipment.Partial
		}
		parsed, code := ParseConcentratorOutput(name, section, at)
		if code != equipment.OK {
			return nil, code
		}
		rows = append(rows, parsed...)
	}
	return rows, equipment.OK
}
