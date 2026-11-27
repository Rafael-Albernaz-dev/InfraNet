package deviceparse

import (
	"regexp"
	"strconv"
	"strings"

	"infradesktop/internal/modules/equipment"
)

var concSensorName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var concSensorReading = regexp.MustCompile(`^([+-]?[0-9]+(?:\.[0-9]+)?)\s*(C|mV|V|RPM|mW|W|mA|A|dBm|%)$`)

func legacySensorFields(name, value string) map[string]string {
	fields := map[string]string{"name": name, "value": value}
	if reading := concSensorReading.FindStringSubmatch(value); reading != nil {
		fields["value"], fields["type"] = reading[1], reading[2]
	}
	return fields
}

var concInventoryDetailFields = map[string]string{
	"reboot-log":     "time message",
	"address-list":   "list address timeout creation-time comment",
	"dhcp-servers":   "name interface address-pool lease-time disabled",
	"dhcp-networks":  "address gateway dns-server comment",
	"dhcp-leases":    "address mac-address host-name server status expires-after comment dynamic",
	"dhcp6-bindings": "address prefix duid server status expires-after comment dynamic",
	"bridges":        "name mtu actual-mtu mac-address protocol-mode vlan-filtering",
	"bridge-ports":   "interface bridge hw pvid frame-types ingress-filtering",
	"bridge-vlans":   "bridge vlan-ids tagged untagged current-tagged current-untagged",
	"switch-ports":   "name switch vlan-mode vlan-header default-vlan-id",
	"switch-hosts":   "mac-address ports vlan-id age switch",
	"switch-vlans":   "switch vlan-id ports",
	"resource-pci":   "device vendor name irq",
	"resource-usb":   "device vendor name speed usb-version",
	"resource-irq":   "irq users cpu active-cpu count",
	"resource-cores": "cpu load irq disk",
	"user-groups":    "name policy skin",
	"ssh-keys":       "user key-type type bits key-owner comment",
	"ethernet":       "name default-name mtu switch poe-out auto-negotiation",
}

func concInventoryOutput(name, raw string) ([]equipment.PPReadRow, equipment.Code) {
	switch name {
	case "firewall-filter", "firewall-nat", "firewall-mangle":
		// ignored: generic parsing returns rows only; the live reader handles CPU and failure diagnostics.
		rows, _, code := ParseConcentratorFirewallSample(name, raw)
		return rows, code
	case "address-lists":
		return concAddressNames(raw)
	case "history-v6":
		return concHistoryTable(raw)
	case "history":
		return concHistoryDetail(raw)
	case "cpu-profile":
		return concProfileRows(raw)
	case "sfp", "poe":
		return concMonitorRows(name, raw)
	case "ssh-private":
		return concTotal(name, raw)
	case "ssh-keys":
		if !strings.Contains(raw, "user=") {
			return concSSHSummary(raw)
		}
	}
	if fields := concInventoryDetailFields[name]; fields != "" {
		return concDetailRows(name, raw, fields)
	}
	return nil, equipment.Invalid
}

func concAddressNames(raw string) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	counts := make(map[string]int)
	for _, line := range strings.Split(strings.TrimRight(raw, "\r\n"), "\n") {
		name := strings.TrimSuffix(line, "\r")
		if name != "" {
			counts[name]++
		}
	}
	for name, count := range counts {
		rows = append(rows, concRow("address-lists", map[string]string{"name": name, "count": strconv.Itoa(count)}))
	}
	return rows, equipment.OK
}

func concProfileRows(raw string) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.Fields(line)
		if len(parts) >= 2 && strings.HasSuffix(parts[len(parts)-1], "%") {
			fields := map[string]string{"name": parts[0], "usage": parts[len(parts)-1]}
			rows = append(rows, concRow("cpu-profile", fields))
		}
	}
	if len(rows) == 0 && !concEmptyTable(raw) {
		return nil, equipment.Partial
	}
	return rows, equipment.OK
}

func concMonitorRows(kind, raw string) ([]equipment.PPReadRow, equipment.Code) {
	const fields = "name status auto-negotiation rate full-duplex sfp-module-present sfp-temperature sfp-rx-power " +
		"sfp-tx-power sfp-supply-voltage poe-out poe-out-status poe-out-voltage poe-out-current poe-out-power"
	var rows []equipment.PPReadRow
	var block strings.Builder
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "name:") && block.Len() != 0 {
			rows = appendMonitorBlock(rows, kind, block.String(), fields)
			block.Reset()
		}
		block.WriteString(line + "\n")
	}
	return appendMonitorBlock(rows, kind, block.String(), fields), equipment.OK
}

func appendMonitorBlock(rows []equipment.PPReadRow, kind, raw, allowed string) []equipment.PPReadRow {
	fields := concSettings(raw, allowed)
	if fields["name"] == "" {
		return rows
	}
	if kind == "sfp" && fields["sfp-module-present"] == "" {
		return rows
	}
	return append(rows, concRow(kind, fields))
}
