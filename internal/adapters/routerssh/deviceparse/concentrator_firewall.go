package deviceparse

import (
	"strconv"
	"strings"

	"infradesktop/internal/modules/equipment"
)

const firewallConfigMarker = "CONC-FIREWALL-CONFIG"
const firewallDisabledMarker = "CONC-FIREWALL-DISABLED"
const firewallEndMarker = "CONC-FIREWALL-END"
const firewallDoneMarker = "CONC-FIREWALL-DONE"

const firewallStatsKeys = "chain action bytes packets dynamic"
const firewallConfigKeys = "chain action dynamic comment protocol src-address dst-address " +
	"src-address-list dst-address-list src-port dst-port to-addresses to-ports new-connection-mark new-packet-mark new-routing-mark"

func firewallReadCommand(menu string) string {
	path := "/ip firewall " + menu
	return `:put ("cpu-start=" . [/system resource get cpu-load]); ` +
		firewallProjection(path+" print stats as-value", "S", firewallStatsKeys) +
		`; :put "` + firewallConfigMarker + `"; ` +
		firewallProjection(path+" print as-value", "C", firewallConfigKeys) +
		`; :put "` + firewallDisabledMarker + `"; :foreach b2id in=[` + path + ` find where disabled=yes] do={` +
		`:put ("X\t" . [:tostr $b2id])}` +
		`; :put "` + firewallEndMarker + `"; :put ("cpu-end=" . [/system resource get cpu-load]); :put "` + firewallDoneMarker + `"`
}

func firewallProjection(command, prefix, keys string) string {
	props := `{"` + strings.ReplaceAll(keys, " ", `";"`) + `"}`
	return `:foreach row in=[` + command + `] do={:put ("` + prefix + `\t" . [:tostr ($row->".id")]); ` +
		`:foreach key in=` + props + ` do={:local data [:tostr ($row->$key)]; ` +
		`:put ($key . "\t" . [:len $data] . "\t" . $data . "|")}}`
}

type FirewallCPUSample struct {
	Before   *uint64
	After    *uint64
	FailedAt string
}

func ParseConcentratorFirewallSample(kind, raw string) ([]equipment.PPReadRow, FirewallCPUSample, equipment.Code) {
	cpu := FirewallCPUSample{}
	begin, raw, ok := firewallLine(raw)
	if !ok || !strings.HasPrefix(begin, "cpu-start=") {
		cpu.FailedAt = "start"
		return nil, cpu, equipment.Partial
	}
	cpu.Before = firewallCPUValue(begin, "cpu-start=")
	stats, raw, ok := firewallRecords(raw, "S\t", firewallConfigMarker, firewallStatsKeys)
	if !ok {
		cpu.FailedAt = "stats"
		return nil, cpu, equipment.Partial
	}
	details, raw, ok := firewallRecords(raw, "C\t", firewallDisabledMarker, firewallConfigKeys)
	if !ok {
		cpu.FailedAt = "config"
		return nil, cpu, equipment.Partial
	}
	disabled, raw, ok := firewallRecords(raw, "X\t", firewallEndMarker, "")
	if !ok {
		cpu.FailedAt = "disabled"
		return nil, cpu, equipment.Partial
	}
	end, raw, ok := firewallLine(raw)
	if !ok || strings.TrimSpace(raw) != firewallDoneMarker {
		cpu.FailedAt = "end"
		return nil, cpu, equipment.Partial
	}
	cpu.After = firewallCPUValue(end, "cpu-end=")
	rows, code := firewallRows(kind, stats, details, disabled)
	if code != equipment.OK {
		cpu.FailedAt = "counters"
	}
	return rows, cpu, code
}

func firewallCPUValue(line, prefix string) *uint64 {
	raw, ok := strings.CutPrefix(line, prefix)
	value, err := strconv.ParseUint(raw, 10, 64)
	if !ok || err != nil || value > 100 {
		return nil
	}
	return &value
}

func firewallRows(kind string, stats, details, disabled []firewallRecord) ([]equipment.PPReadRow, equipment.Code) {
	byID := make(map[string]map[string]string, len(details))
	for _, record := range details {
		byID[record.id] = record.fields
	}
	disabledByID := make(map[string]bool, len(disabled))
	for _, record := range disabled {
		disabledByID[record.id] = true
	}
	rows := make([]equipment.PPReadRow, 0, len(stats))
	for _, record := range stats {
		fields := record.fields
		if fields["chain"] == "" || fields["action"] == "" || !concNumber(fields["bytes"]) || !concNumber(fields["packets"]) {
			return nil, equipment.Partial
		}
		detail := byID[record.id]
		if detail["chain"] == fields["chain"] && detail["action"] == fields["action"] {
			mergeFirewallFields(fields, detail)
		}
		fields["disabled"] = "no"
		if disabledByID[record.id] {
			fields["disabled"] = "yes"
		}
		fields["dynamic"] = firewallFlag(fields["dynamic"])
		row := concRow(kind, fields)
		row.RowID = record.id
		rows = append(rows, row)
	}
	return rows, equipment.OK
}

func mergeFirewallFields(fields, detail map[string]string) {
	for key, value := range detail {
		if fields[key] == "" && value != "" {
			fields[key] = value
		}
	}
}

func firewallFlag(raw string) string {
	if raw == "yes" || raw == "true" {
		return "yes"
	}
	return "no"
}
