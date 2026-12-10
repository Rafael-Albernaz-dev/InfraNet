package radioparse

import (
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"net/netip"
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

type IgnoredClientMetric struct {
	Interface string
	Field     string
	Shape     string
}

type IgnoredRadioMetrics struct {
	Monitor []IgnoredMonitorMetric
	Clients []IgnoredClientMetric
}

func ParseRadioAP(text string) (*equipment.RadioReading, equipment.Code) {
	// ignored: ParseRadioAP returns only reading and code; callers wanting skipped fields use ParseRadioAPWithIgnored.
	reading, _, code := ParseRadioAPWithIgnored(text)
	return reading, code
}

func ParseRadioAPWithIgnored(text string) (*equipment.RadioReading, IgnoredRadioMetrics, equipment.Code) {
	var ignored IgnoredRadioMetrics
	if len(text) > equipment.PPWireBytes {
		return nil, ignored, equipment.Limit
	}
	text = strings.ReplaceAll(text, "\r", "")
	if routeros.CollectorSyntaxDiagnostic(text) {
		return nil, ignored, equipment.CollectorDefect
	}
	parts, ok := radioAPSections(text)
	if !ok {
		r, c := PartialReading("markers", len(text))
		return r, ignored, c
	}
	resource := radioColon(parts[0])
	if !strings.HasPrefix(resource["version"], "6.") {
		return nil, ignored, equipment.RadioCodeUnsupported
	}
	reading := &equipment.RadioReading{Family: equipment.RadioRouterOSWirelessV6, Version: resource["version"],
		Perspective: "AP", DeviceUptime: resource["uptime"], Interfaces: []equipment.RadioInterface{},
		Clients: []equipment.RadioClient{}, Metrics: []equipment.RadioMetric{}}
	if !parseRadioAPCPU(reading, resource, parts[3], parts[5]) {
		r, c := PartialReading("cpu", len(text))
		return r, ignored, c
	}
	if len(parts) > 6 {
		addRadioHealth(reading, radioColon(parts[6]))
	}
	index, disabled, rawMasters, reason := parseRadioAPInterfaces(reading, parts[1])
	if reason != "" {
		r, c := PartialReading(reason, len(text))
		return r, ignored, c
	}
	monIgnored, reason := parseRadioAPMonitors(reading, index, disabled, parts[2])
	ignored.Monitor = monIgnored
	if reason != "" {
		r, c := PartialReading(reason, len(text))
		return r, ignored, c
	}
	clientIgnored, reason := parseRadioAPClientsWithMasters(reading, index, disabled, rawMasters, parts[4])
	ignored.Clients = clientIgnored
	if reason != "" {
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
	addRadioResources(reading, resource)
	return true
}

func parseRadioAPInterfaces(
	reading *equipment.RadioReading, text string,
) (map[string]int, map[string]bool, []string, string) {
	rows, valid := radioFlaggedRecords(text)
	if !valid || len(rows) == 0 || len(rows) > 32 {
		return nil, nil, nil, "interface-count"
	}
	index := map[string]int{}
	disabled := map[string]bool{}
	seenDisplay := map[string]bool{}
	var rawMasters []string
	for _, row := range rows {
		fields := row.fields
		name := fields["name"]
		display := strings.TrimSpace(name)
		if !equipment.ValidText(display, 80) {
			return nil, nil, nil, "interface-identity"
		}
		// ignored: only interface name uniqueness matters, not slot index
		if _, exists := index[name]; exists || disabled[name] || seenDisplay[display] {
			return nil, nil, nil, "interface-identity"
		}
		if strings.ContainsRune(row.flags, 'X') {
			disabled[name] = true
			continue
		}
		mac, valid := equipment.RadioMAC(fields["mac-address"])
		if !valid {
			return nil, nil, nil, "interface-identity"
		}
		seenDisplay[display] = true
		rawMaster := fields["master-interface"]
		iface := equipment.RadioInterface{Name: display, Master: strings.TrimSpace(rawMaster), BSSID: mac,
			SSID: fields["ssid"], Band: fields["band"], ConfiguredWidth: fields["channel-width"], Metrics: []equipment.RadioMetric{}}
		if !addRadioMetric(&iface.Metrics, fields, radioMetricSpec{"frequency", "frequency", "MHz", "configuration", 1}) {
			return nil, nil, nil, "interface-metric"
		}
		index[name] = len(reading.Interfaces)
		rawMasters = append(rawMasters, rawMaster)
		reading.Interfaces = append(reading.Interfaces, iface)
	}
	if len(reading.Interfaces) == 0 {
		return nil, nil, nil, "interface-count"
	}
	return index, disabled, rawMasters, ""
}

func parseRadioAPMonitors(
	reading *equipment.RadioReading, index map[string]int, disabled map[string]bool, text string,
) ([]IgnoredMonitorMetric, string) {
	blocks := strings.Split(text, "L07-INTERFACE=")
	if strings.TrimSpace(blocks[0]) != "" || len(blocks) > len(reading.Interfaces)+len(disabled)+1 {
		return nil, "monitor-count"
	}
	seen := map[string]bool{}
	seenDisabled := map[string]bool{}
	var ignored []IgnoredMonitorMetric
	for _, block := range blocks[1:] {
		name, body, found := strings.Cut(block, "\n")
		if disabled[name] {
			if seenDisabled[name] {
				return ignored, "monitor-identity"
			}
			seenDisabled[name] = true
			continue
		}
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
	if len(seen) != len(reading.Interfaces) {
		return ignored, "monitor-count"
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
	if !addRadioMetricWithMax(&iface.Metrics, fields, radioMetricSpec{"overall-tx-ccq", "ccq", "%", "AP → CPE", 1}, 200) {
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

func parseRadioAPClients(
	reading *equipment.RadioReading, index map[string]int, disabled map[string]bool, text string,
) ([]IgnoredClientMetric, string) {
	return parseRadioAPClientsWithMasters(reading, index, disabled, nil, text)
}

func parseRadioAPClientsWithMasters(
	reading *equipment.RadioReading, index map[string]int, disabled map[string]bool, rawMasters []string, text string,
) ([]IgnoredClientMetric, string) {
	rows, valid := radioRecords(text)
	if !valid || len(rows) > equipment.RadioMaxClients {
		return nil, "client-parse"
	}
	macs := map[string]bool{}
	counts := make([]int, len(reading.Interfaces))
	var ignored []IgnoredClientMetric
	for _, fields := range rows {
		if disabled[fields["interface"]] {
			continue
		}
		mac, valid := equipment.RadioMAC(fields["mac-address"])
		i, exists := index[fields["interface"]]
		if !valid || !exists || macs[fields["interface"]+mac] {
			return ignored, "client-identity"
		}
		macs[fields["interface"]+mac] = true
		counts[i]++
		client := equipment.RadioClient{MAC: mac, Name: fields["radio-name"], Interface: reading.Interfaces[i].Name,
			BSSID: reading.Interfaces[i].BSSID, Uptime: fields["uptime"], LastActivity: fields["last-activity"],
			Metrics: []equipment.RadioMetric{}}
		client.Counters = radioPairCounters(fields)
		if ip, err := netip.ParseAddr(fields["last-ip"]); err == nil && ip.IsGlobalUnicast() {
			client.LastIP = ip.String()
		}
		ignored = append(ignored, addRadioAPClientMetrics(&client.Metrics, fields)...)
		reading.Clients = append(reading.Clients, client)
	}
	return ignored, validateRadioAPRegistration(reading.Interfaces, index, counts, rawMasters)
}

func validateRadioAPRegistration(
	interfaces []equipment.RadioInterface, index map[string]int, counts []int, rawMasters []string,
) string {
	for slot := range interfaces {
		iface := &interfaces[slot]
		if iface.Clients == nil || counts[slot] != *iface.Clients {
			return "registration-count"
		}
		rawMaster := iface.Master
		if slot < len(rawMasters) {
			rawMaster = rawMasters[slot]
		}
		if rawMaster != "" {
			masterSlot, exists := index[rawMaster]
			if !exists || masterSlot == slot {
				return "master-interface"
			}
			iface.Master = interfaces[masterSlot].Name
		}
	}
	return ""
}

func addRadioAPClientMetrics(metrics *[]equipment.RadioMetric, fields map[string]string) []IgnoredClientMetric {
	var ignored []IgnoredClientMetric
	for _, field := range radioAPClientMetricFields {
		raw, exists := fields[field.k]
		if !exists || raw == "" {
			continue
		}
		maxPct := 100.0
		if field.k == "tx-ccq" || field.k == "rx-ccq" {
			maxPct = 200.0
		}
		metric, valid := radioMetricWithMax(raw, field.n, field.u, field.d, 1, maxPct)
		if valid {
			*metrics = append(*metrics, metric)
			continue
		}
		ignored = append(ignored, IgnoredClientMetric{
			Interface: fields["interface"],
			Field:     field.k,
			Shape:     maskMetricShape(raw),
		})
	}
	return ignored
}

func maskMetricShape(raw string) string {
	if len(raw) > 64 {
		raw = raw[:64]
	}
	buf := make([]byte, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c >= '0' && c <= '9':
			buf[i] = '9'
		case c <= ' ' || c >= 0x7f:
			buf[i] = '_'
		default:
			buf[i] = c
		}
	}
	return string(buf)
}
