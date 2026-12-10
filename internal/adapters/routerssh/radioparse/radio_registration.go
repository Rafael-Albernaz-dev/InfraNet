package radioparse

import (
	"strings"

	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
)

// The identity projection limits Registration rows to actual AP interfaces.
const RadioRegistrationCommand = `:put "L07-INTERFACES"; /interface wireless print detail without-paging; ` +
	`:put "L07-CLIENTS"; /interface wireless registration-table print stats detail without-paging; :put "L07-DONE"`

func ParseRadioRegistration(text string) (*equipment.RadioReading, equipment.Code) {
	if len(text) > equipment.PPWireBytes {
		return nil, equipment.Limit
	}
	clean := strings.TrimSpace(strings.ReplaceAll(text, "\r", ""))
	if routeros.CollectorSyntaxDiagnostic(clean) {
		return nil, equipment.CollectorDefect
	}
	if !strings.HasPrefix(clean, "L07-INTERFACES\n") || !strings.HasSuffix(clean, "\nL07-DONE") {
		return nil, equipment.Partial
	}
	clean = strings.TrimSuffix(strings.TrimPrefix(clean, "L07-INTERFACES\n"), "\nL07-DONE")
	interfaces, clients, ok := strings.Cut(clean, "\nL07-CLIENTS")
	if !ok {
		return nil, equipment.Partial
	}
	r := &equipment.RadioReading{Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP", Clients: []equipment.RadioClient{}}
	index, disabled, code := registrationInterfaces(r, interfaces, clients)
	if code != equipment.OK {
		return nil, code
	}
	// ignored: optional metrics do not invalidate an otherwise complete Registration.
	_, reason := parseRadioAPClients(r, index, disabled, clients)
	if reason != "" {
		return PartialReading(reason, len(text))
	}
	return r, equipment.OK
}

func registrationInterfaces(r *equipment.RadioReading, interfaces, clients string) (map[string]int, map[string]bool, equipment.Code) {
	rows, ok := radioFlaggedRecords(interfaces)
	entries, valid := radioRecords(clients)
	if !ok || !valid || len(rows) > 32 || len(entries) > equipment.RadioMaxClients {
		return nil, nil, equipment.Partial
	}
	counts := countRegistrationEntries(entries)
	return collectRegistrationAPInterfaces(r, rows, counts)
}

func countRegistrationEntries(entries []map[string]string) map[string]int {
	counts := make(map[string]int, len(entries))
	for _, entry := range entries {
		counts[entry["interface"]]++
	}
	return counts
}

func collectRegistrationAPInterfaces(
	r *equipment.RadioReading, rows []radioRecordRow, counts map[string]int,
) (map[string]int, map[string]bool, equipment.Code) {
	index, excluded, seenDisplay := map[string]int{}, map[string]bool{}, map[string]bool{}
	activeCount, stationCount := 0, 0
	for _, row := range rows {
		name, display, ok := uniqueRegistrationInterfaceName(row.fields["name"], index, excluded, seenDisplay)
		if !ok {
			return nil, nil, equipment.Partial
		}
		if strings.ContainsRune(row.flags, 'X') {
			excluded[name] = true
			continue
		}
		activeCount++
		mode := strings.TrimSpace(row.fields["mode"])
		if !registrationAPMode(mode) {
			if radioStationMode(mode) {
				stationCount++
			}
			excluded[name] = true
			continue
		}
		bssid, valid := equipment.RadioMAC(row.fields["mac-address"])
		if !valid {
			return nil, nil, equipment.Partial
		}
		seenDisplay[display] = true
		n := counts[name]
		index[name] = len(r.Interfaces)
		r.Interfaces = append(r.Interfaces, equipment.RadioInterface{Name: display, BSSID: bssid, SSID: row.fields["ssid"], Clients: &n})
	}
	return index, excluded, registrationEmptyOutcome(len(index), activeCount, stationCount)
}

func uniqueRegistrationInterfaceName(
	raw string, index map[string]int, excluded, seenDisplay map[string]bool,
) (string, string, bool) {
	display := strings.TrimSpace(raw)
	if !equipment.ValidText(display, 80) || excluded[raw] || seenDisplay[display] {
		return "", "", false
	}
	// ignored: only the presence of an existing interface matters.
	_, duplicate := index[raw]
	return raw, display, !duplicate
}

func registrationEmptyOutcome(apInterfaces, activeCount, stationCount int) equipment.Code {
	if apInterfaces > 0 {
		return equipment.OK
	}
	if activeCount > 0 && stationCount == activeCount {
		return equipment.APRegistrationStationMode
	}
	return equipment.RadioCodeUnsupported
}

func registrationAPMode(mode string) bool {
	return mode == "ap-bridge" || mode == "bridge" || mode == "wds-slave"
}
