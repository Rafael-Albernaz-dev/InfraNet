package deviceparse

import (
	"strings"

	"infradesktop/internal/modules/equipment"
)

const (
	AccessListRows  = "access-list"
	accessListStart = "INFRANET-ACL"
	accessListEnd   = "INFRANET-ACL-END"
	accessListRow   = "ACL"
)

var accessListFields = []string{"mac-address", "interface", "signal-range", "authentication", "forwarding", "comment"}

func AccessListCommand(menu string, legacy bool) string {
	fields := []string{"mac-address", "interface", "signal-range", "action", "client-isolation", "comment"}
	if legacy {
		fields = accessListFields
	}
	var command strings.Builder
	command.WriteString(`:put "` + accessListStart + `"; :foreach rule in=[` + menu + ` print as-value] do={:put ("` + accessListRow + `"`)
	for _, field := range append([]string{"disabled"}, fields...) {
		command.WriteString(` . "\t" . [:tostr ($rule->"` + field + `")]`)
	}
	command.WriteString(`)}; :put "` + accessListEnd + `"`)
	return command.String()
}

func ParseAccessList(raw string, legacy bool) ([]equipment.PPReadRow, equipment.Code) {
	lines := strings.Split(strings.Trim(raw, "\r\n"), "\n")
	if len(lines) < 2 || strings.TrimSpace(lines[0]) != accessListStart ||
		strings.TrimSpace(lines[len(lines)-1]) != accessListEnd {
		return nil, equipment.Partial
	}
	rows := make([]equipment.PPReadRow, 0, len(lines)-2)
	for _, line := range lines[1 : len(lines)-1] {
		fields := strings.SplitN(strings.TrimSuffix(line, "\r"), "\t", len(accessListFields)+2)
		if len(fields) != len(accessListFields)+2 || fields[0] != accessListRow {
			return nil, equipment.Partial
		}
		values := map[string]string{"disabled": aclFlag(fields[1])}
		for i, name := range accessListFields {
			values[name] = fields[i+2]
		}
		normalizeACL(values, legacy)
		rows = append(rows, equipment.PPReadRow{Kind: AccessListRows, Conc: &equipment.ConcentratorData{Fields: values}})
	}
	return rows, equipment.OK
}

func aclFlag(flag string) string {
	switch flag {
	case "true", "yes":
		return "yes"
	case "false", "no":
		return "no"
	default:
		return flag
	}
}

func normalizeACL(values map[string]string, legacy bool) {
	if legacy {
		values["authentication"] = aclFlag(values["authentication"])
		values["forwarding"] = aclFlag(values["forwarding"])
		return
	}
	// The WiFi package exposes isolation, the inverse of legacy forwarding.
	switch aclFlag(values["forwarding"]) {
	case "yes":
		values["forwarding"] = "no"
	case "no":
		values["forwarding"] = "yes"
	default:
		values["forwarding"] = ""
	}
}
