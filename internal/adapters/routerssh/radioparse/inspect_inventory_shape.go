package radioparse

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var inventoryHealthName = regexp.MustCompile(
	`^(?:(?:cpu|board|phy[0-9]*|sfp[0-9]*|switch[0-9]*|psu[0-9]*|fan[0-9]*|poe|input|output|power)-)?` +
		`(?:temperature[0-9]*|voltage[0-9]*|current|power|fan-speed|fan-state|fan-mode|state|speed|rpm|watts)$`,
)

func inventoryProbeShape(raw, name string) (string, bool) {
	switch name {
	case "firewall-address-lists", "firewall-address-lists-legacy":
		return inventoryAddressListCounts(raw), true
	case "system-health", "system-health-detail":
		return inventoryHealthShape(raw), true
	case "system-reboot-log":
		return inventoryRebootShape(raw), true
	case "cpu-profile":
		return inventoryProfileShape(raw), true
	}
	return "", false
}

func inventoryAddressListCounts(raw string) string {
	counts := map[string]int{}
	var order []string
	for _, line := range strings.Split(raw, "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		if counts[name] == 0 {
			order = append(order, name)
		}
		counts[name]++
	}
	var result []string
	for i, name := range order {
		result = append(result, fmt.Sprintf("lista-%d=%d", i+1, counts[name]))
	}
	return strings.Join(result, "\n")
}

func inventoryRebootShape(raw string) string {
	var events []string
	for _, line := range strings.Split(strings.ToLower(raw), "\n") {
		reason := ""
		switch {
		case strings.Contains(line, "power outage"):
			reason = "power-outage"
		case strings.Contains(line, "without proper shutdown"):
			reason = "unexpected-shutdown"
		case strings.Contains(line, "watchdog") && strings.Contains(line, "reboot"):
			reason = "watchdog"
		case strings.Contains(line, "router rebooted") || strings.Contains(line, "rebooting"):
			reason = "reboot"
		}
		if reason == "" {
			continue
		}
		event := "reason=" + reason
		if stamp := strings.TrimSpace(inventoryRebootTime.FindString(line)); stamp != "" {
			event += " time=" + strings.ReplaceAll(stamp, " ", "T")
		}
		events = append(events, event)
	}
	return strings.Join(events, "\n")
}

var inventoryProfileUsage = regexp.MustCompile(`^[0-9]{1,3}(?:\.[0-9]{1,3})?%$`)
var inventoryRebootTime = regexp.MustCompile(
	`^\s*(?:(?:[0-9]{4}-[0-9]{2}-[0-9]{2}|[a-z]{3}/[0-9]{2}/[0-9]{4}) +)?[0-9]{2}:[0-9]{2}:[0-9]{2}\b`,
)

const inventoryProfileCategories = "bridging console dhcp dns ethernet firewall idle ipsec kvm logging " +
	"management networking ppp profiling queuing routing ssh system total unclassified winbox wireless"

func inventoryProfileShape(raw string) string {
	allowed := strings.Fields(inventoryProfileCategories)
	var shape []string
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !inventoryProfileUsage.MatchString(fields[len(fields)-1]) {
			continue
		}
		name := fields[0]
		if !slices.Contains(allowed, name) {
			name = "other"
		}
		row := "name=" + name + " usage=" + fields[len(fields)-1]
		if len(fields) == 3 && (fields[1] == "all" || fields[1] == "total" || inspectCount.MatchString(fields[1])) {
			row += " cpu=" + fields[1]
		}
		shape = append(shape, row)
	}
	return strings.Join(shape, "\n")
}

func inventoryHealthShape(raw string) string {
	var sensors []string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		name, unit, state := inventorySensorParts(line)
		if inventoryHealthName.MatchString(name) {
			sensors = append(sensors, "name="+name+" unit="+inventorySensorUnit(name, unit)+" state="+strconv.FormatBool(state))
		}
	}
	return strings.Join(sensors, "\n")
}

func inventorySensorParts(line string) (name, unit string, state bool) {
	if fields := inspectColon.FindStringSubmatch(line); fields != nil {
		name = strings.ToLower(fields[2])
		return name, "", strings.HasSuffix(name, "-state") || strings.HasSuffix(name, "-mode")
	}
	for _, pair := range inspectAssignments.FindAllStringSubmatch(line, -1) {
		switch pair[1] {
		case "name":
			name = strings.Trim(pair[2], `"`)
		case "type", "unit":
			unit = strings.Trim(pair[2], `"`)
		case "state", "status":
			state = pair[2] != "" && pair[2] != `""`
		}
	}
	if name == "" {
		fields := strings.Fields(line)
		if len(fields) >= 4 {
			if inspectCount.MatchString(fields[0]) {
				return fields[1], fields[len(fields)-1], false
			}
		}
	}
	return name, unit, state
}

func inventorySensorUnit(name, unit string) string {
	if slices.Contains([]string{"C", "V", "A", "W", "RPM", "rpm"}, unit) {
		return unit
	}
	for _, candidate := range []struct{ name, unit string }{
		{"temperature", "C"}, {"voltage", "V"}, {"current", "A"}, {"power", "W"}, {"speed", "RPM"}, {"rpm", "RPM"},
	} {
		if strings.HasSuffix(name, candidate.name) {
			return candidate.unit
		}
	}
	return "—"
}

func inventoryColumnShape(line string, known []string) string {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "Columns:") && !strings.HasPrefix(trimmed, "# ") {
		return ""
	}
	text := strings.TrimPrefix(strings.TrimPrefix(trimmed, "Columns:"), "# ")
	var labels []string
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		if slices.Contains(known, word) {
			labels = append(labels, word)
		}
	}
	if len(labels) == 0 {
		return ""
	}
	return "columns: " + strings.Join(labels, " ")
}

func inventoryHasTabularRows(name string) bool {
	switch name {
	case "bridge-vlan", "dhcp-network", "dhcp6-server", "ethernet-poe", "resource-pci", "resource-usb", "resource-irq":
		return true
	}
	return false
}
