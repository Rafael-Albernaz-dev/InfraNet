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
	counts := map[string]int{}
	for _, entry := range entries {
		counts[entry["interface"]]++
	}
	index, excluded := map[string]int{}, map[string]bool{}
	for _, row := range rows {
		f := row.fields
		name := f["name"]
		if !equipment.ValidText(name, 80) || excluded[name] {
			return nil, nil, equipment.Partial
		}
		// ignored: only the presence of an existing interface matters.
		if _, duplicate := index[name]; duplicate {
			return nil, nil, equipment.Partial
		}
		if strings.ContainsRune(row.flags, 'X') || !registrationAPMode(f["mode"]) {
			excluded[name] = true
			continue
		}
		bssid, valid := equipment.RadioMAC(f["mac-address"])
		if !valid {
			return nil, nil, equipment.Partial
		}
		n := counts[name]
		index[name] = len(r.Interfaces)
		r.Interfaces = append(r.Interfaces, equipment.RadioInterface{Name: name, BSSID: bssid, SSID: f["ssid"], Clients: &n})
	}
	if len(index) == 0 {
		return nil, nil, equipment.RadioCodeUnsupported
	}
	return index, excluded, equipment.OK
}

func registrationAPMode(mode string) bool {
	return mode == "ap-bridge" || mode == "bridge" || mode == "wds-slave"
}
