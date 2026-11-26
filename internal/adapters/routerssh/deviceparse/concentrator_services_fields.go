package deviceparse

import (
	"slices"
	"strings"

	"infradesktop/internal/modules/equipment"
)

// Keep the list read as a single RouterOS operation because it yields all
// configured rows, including disabled services. Only screen fields are emitted.
const serviceListFields = `:foreach b1row in=[/ip service print as-value] do={` +
	`:if ([$b1flag ($b1row->"dynamic")]="no") do={` +
	`:put ("0 name=".($b1row->"name")." port=".($b1row->"port").` +
	`" address=".[:tostr ($b1row->"address")]." disabled=".[$b1flag ($b1row->"disabled")].` +
	`" vrf=".($b1row->"vrf"))}}`

var serviceSettingsFields = map[string]struct{ menu, fields string }{
	"snmp":             {"/snmp", "enabled trap-target"},
	"mac-telnet":       {"/tool mac-server", "allowed-interface-list"},
	"mac-winbox":       {"/tool mac-server mac-winbox", "allowed-interface-list"},
	"neighbors":        {"/ip neighbor discovery-settings", "discover-interface-list"},
	"bandwidth-server": {"/tool bandwidth-server", "enabled authenticate"},
	"proxy":            {"/ip proxy", "enabled port"},
	"socks":            {"/ip socks", "enabled port"},
	"upnp":             {"/ip upnp", "enabled"},
}

var ConcServicesFieldsCommand = buildConcServicesFieldsCommand()

func buildConcServicesFieldsCommand() string {
	const flag = `:local b1flag do={:local b1text [:tostr $1]; ` +
		`:if (($b1text="true")||($b1text="yes")) do={:return "yes"}; :return "no"}; `
	var script strings.Builder
	script.WriteString(flag)
	for _, name := range concentratorScopes[equipment.ConcServices] {
		script.WriteString(`:put "` + servicesMarker + name + `"; `)
		if name == "ip-services" {
			script.WriteString(`:do {` + serviceListFields + `} on-error={:put "` + serviceFieldFailure(name, "list") + `"}; `)
			continue
		}
		setting := serviceSettingsFields[name]
		for _, field := range strings.Fields(setting.fields) {
			value := "[" + setting.menu + " get " + field + "]"
			failure := serviceFieldFailure(name, field)
			script.WriteString(`:do {:put ("` + field + `: ".[:tostr ` + value + `])} ` +
				`on-error={:put "` + failure + `"}; `)
		}
	}
	return strings.TrimSpace(script.String())
}

const serviceFieldFailurePrefix = "B1-FIELD-UNAVAILABLE:"

func serviceFieldFailure(name, field string) string {
	return serviceFieldFailurePrefix + name + ":" + field
}

func ConcServicesUnavailableField(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		tag, found := strings.CutPrefix(strings.TrimSpace(line), serviceFieldFailurePrefix)
		if !found {
			continue
		}
		name, field, split := strings.Cut(tag, ":")
		if split && (tag == "ip-services:list" || slices.Contains(strings.Fields(serviceSettingsFields[name].fields), field)) {
			return tag
		}
	}
	return ""
}

func NormalizeConcServicesFields(rows []equipment.PPReadRow) {
	for _, row := range rows {
		fields := row.Conc.Fields
		for _, key := range []string{"enabled", "authenticate"} {
			switch fields[key] {
			case "true":
				fields[key] = "yes"
			case "false":
				fields[key] = "no"
			}
		}
		switch row.Kind {
		case "ip-services":
			fields["address"] = strings.ReplaceAll(fields["address"], ";", ",")
		case "snmp":
			fields["trap-target"] = strings.ReplaceAll(fields["trap-target"], ";", ",")
		}
	}
}
