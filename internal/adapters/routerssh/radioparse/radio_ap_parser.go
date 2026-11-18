package radioparse

import (
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"regexp"
	"strconv"
	"strings"
)

var radioAPMarkers = []string{
	"L07-CPU-BEFORE", "L07-INTERFACES", "L07-MONITORS", "L07-CPU-DURING",
	"L07-CLIENTS", "L07-CPU-AFTER", "L07-DONE",
}

var radioAPMonitorPowerPattern = regexp.MustCompile(`(?:^|,)([A-Za-z0-9-]+):(-?[0-9]+)\([^)]*\)`)

type IgnoredMonitorMetric struct {
	Interface string
	Field     string
}

func ParseRadioAP(text string) (*equipment.RadioReading, equipment.Code) {
	// ignored: ParseRadioAP returns only reading and code; callers wanting skipped fields use ParseRadioAPWithIgnored.
	reading, _, code := ParseRadioAPWithIgnored(text)
	return reading, code
}

func ParseRadioAPWithIgnored(text string) (*equipment.RadioReading, []IgnoredMonitorMetric, equipment.Code) {
	if len(text) > equipment.PPWireBytes {
		return nil, nil, equipment.Limit
	}
	text = strings.ReplaceAll(text, "\r", "")
	if routeros.CollectorSyntaxDiagnostic(text) {
		return nil, nil, equipment.CollectorDefect
	}
	parts, ok := radioMarkerSections(text, radioAPMarkers)
	if !ok || len(parts) != 6 {
		r, c := PartialReading("markers", len(text))
		return r, nil, c
	}
	resource := radioColon(parts[0])
	if !strings.HasPrefix(resource["version"], "6.") {
		return nil, nil, equipment.RadioCodeUnsupported
	}
	reading := &equipment.RadioReading{Family: equipment.RadioRouterOSWirelessV6, Version: resource["version"],
		Perspective: "AP", DeviceUptime: resource["uptime"], Interfaces: []equipment.RadioInterface{},
		Clients: []equipment.RadioClient{}, Metrics: []equipment.RadioMetric{}}
	if !parseRadioAPCPU(reading, resource, parts[3], parts[5]) {
		r, c := PartialReading("cpu", len(text))
		return r, nil, c
	}
	index, reason := parseRadioAPInterfaces(reading, parts[1])
	if reason != "" {
		r, c := PartialReading(reason, len(text))
		return r, nil, c
	}
	ignored, reason := parseRadioAPMonitors(reading, index, parts[2])
	if reason != "" {
		r, c := PartialReading(reason, len(text))
		return r, ignored, c
	}
	if reason = parseRadioAPClients(reading, index, parts[4]); reason != "" {
		r, c := PartialReading(reason, len(text))
		return r, ignored, c
	}
	return reading, ignored, equipment.OK
}

func parseRadioAPCPU(reading *equipment.RadioReading, resource map[string]string, during, after string) bool {
	values := []string{resource["cpu-load"], strings.TrimSpace(strings.TrimPrefix(during, "cpu-load=")),
		strings.TrimSpace(strings.TrimPrefix(after, "cpu-load="))}
	for _, raw := range values {
		value, err := strconv.Atoi(strings.TrimSuffix(raw, "%"))
		if err != nil || value < 0 || value > 100 {
			return false
		}
		reading.CPU = append(reading.CPU, value)
	}
	return true
}

func parseRadioAPInterfaces(reading *equipment.RadioReading, text string) (map[string]int, string) {
	rows, valid := radioRecords(text)
	if !valid || len(rows) == 0 || len(rows) > 32 {
		return nil, "interface-count"
	}
	index := map[string]int{}
	for _, fields := range rows {
		name := fields["name"]
		if !equipment.ValidText(name, 80) {
			return nil, "interface-identity"
		}
		if _, exists := index[name]; exists {
			return nil, "interface-identity"
		}
		mac, valid := equipment.RadioMAC(fields["mac-address"])
		if !valid {
			return nil, "interface-identity"
		}
		iface := equipment.RadioInterface{Name: name, Master: fields["master-interface"], BSSID: mac,
			Band: fields["band"], ConfiguredWidth: fields["channel-width"], Metrics: []equipment.RadioMetric{}}
		if !addRadioMetric(&iface.Metrics, fields, radioMetricSpec{"frequency", "frequency", "MHz", "configuration", 1}) {
			return nil, "interface-metric"
		}
		index[name] = len(reading.Interfaces)
		reading.Interfaces = append(reading.Interfaces, iface)
	}
	return index, ""
}

func parseRadioAPMonitors(
	reading *equipment.RadioReading, index map[string]int, text string,
) ([]IgnoredMonitorMetric, string) {
	blocks := strings.Split(text, "L07-INTERFACE=")
	if strings.TrimSpace(blocks[0]) != "" || len(blocks) != len(reading.Interfaces)+1 {
		return nil, "monitor-count"
	}
	seen := map[string]bool{}
	var ignored []IgnoredMonitorMetric
	for _, block := range blocks[1:] {
		name, body, found := strings.Cut(block, "\n")
		i, exists := index[name]
		if !found || !exists || seen[name] {
			return ignored, "monitor-identity"
		}
		seen[name] = true
		ifaceIgnored, reason := populateRadioAPMonitor(&reading.Interfaces[i], radioColon(body))
		ignored = append(ignored, ifaceIgnored...)
		if reason != "" {
			return ignored, reason
		}
	}
	return ignored, ""
}

func populateRadioAPMonitor(
	iface *equipment.RadioInterface, fields map[string]string,
) ([]IgnoredMonitorMetric, string) {
	if fields["status"] != "running-ap" {
		return nil, "monitor-status"
	}
	clients, err := strconv.Atoi(fields["registered-clients"])
	if err != nil || clients < 0 || clients > equipment.RadioMaxClients {
		return nil, "client-count"
	}
	iface.Clients = &clients
	iface.Channel, iface.Power = fields["channel"], fields["current-tx-powers"]
	var ignored []IgnoredMonitorMetric
	if !addRadioAPMonitorPower(iface) {
		iface.Power = ""
		iface.PowerMetrics = nil
		ignored = append(ignored, IgnoredMonitorMetric{Interface: iface.Name, Field: "current-tx-powers"})
	}
	if !addRadioMetric(&iface.Metrics, fields, radioMetricSpec{"noise-floor", "noise", "dBm", "receive", 1}) {
		ignored = append(ignored, IgnoredMonitorMetric{Interface: iface.Name, Field: "noise-floor"})
	}
	if !addRadioMetric(&iface.Metrics, fields, radioMetricSpec{"overall-tx-ccq", "ccq", "%", "AP → CPE", 1}) {
		ignored = append(ignored, IgnoredMonitorMetric{Interface: iface.Name, Field: "overall-tx-ccq"})
	}
	return ignored, ""
}

func addRadioAPMonitorPower(iface *equipment.RadioInterface) bool {
	if iface.Power == "" {
		return true
	}
	matches := radioAPMonitorPowerPattern.FindAllStringSubmatch(iface.Power, -1)
	if len(matches) == 0 {
		return false
	}
	metrics := make([]equipment.RadioMetric, 0, len(matches))
	for _, match := range matches {
		metric, ok := radioMetric(match[2], "power_"+match[1], "dBm", "AP → CPE", 1)
		if !ok {
			return false
		}
		metric.Label = "Potência · " + match[1]
		metrics = append(metrics, metric)
	}
	iface.PowerMetrics = metrics
	return true
}

func parseRadioAPClients(reading *equipment.RadioReading, index map[string]int, text string) string {
	rows, valid := radioRecords(text)
	if !valid || len(rows) > equipment.RadioMaxClients {
		return "client-parse"
	}
	macs := map[string]bool{}
	counts := map[string]int{}
	for _, fields := range rows {
		mac, valid := equipment.RadioMAC(fields["mac-address"])
		i, exists := index[fields["interface"]]
		if !valid || !exists || macs[fields["interface"]+mac] {
			return "client-identity"
		}
		macs[fields["interface"]+mac] = true
		counts[fields["interface"]]++
		client := equipment.RadioClient{MAC: mac, Name: fields["radio-name"], Interface: fields["interface"],
			BSSID: reading.Interfaces[i].BSSID, Uptime: fields["uptime"], LastActivity: fields["last-activity"],
			Metrics: []equipment.RadioMetric{}}
		client.Counters = radioPairCounters(fields)
		if !addRadioAPClientMetrics(&client.Metrics, fields) {
			return "client-metric"
		}
		reading.Clients = append(reading.Clients, client)
	}
	return validateRadioAPRegistration(reading.Interfaces, index, counts)
}

func validateRadioAPRegistration(interfaces []equipment.RadioInterface, index map[string]int, counts map[string]int) string {
	for _, iface := range interfaces {
		if iface.Clients == nil || counts[iface.Name] != *iface.Clients {
			return "registration-count"
		}
		if iface.Master != "" {
			if _, exists := index[iface.Master]; !exists || iface.Master == iface.Name {
				return "master-interface"
			}
		}
	}
	return ""
}

func addRadioAPClientMetrics(metrics *[]equipment.RadioMetric, fields map[string]string) bool {
	for _, field := range radioAPClientMetricFields {
		if !addRadioMetric(metrics, fields, radioMetricSpec{field.k, field.n, field.u, field.d, 1}) {
			return false
		}
	}
	return true
}
