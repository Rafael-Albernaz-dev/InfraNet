package deviceparse

import (
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
)

var concDetailFields = map[string]string{
	"addresses":     "address network interface actual-interface comment",
	"routes-v6":     "dst-address gateway gateway-status distance type comment",
	"routes-v7":     "dst-address gateway immediate-gw distance routing-table comment",
	"default-route": "dst-address gateway gateway-status immediate-gw distance routing-table",
	"ipv4-pools":    "name ranges next-pool",
	"ipv6-pools":    "name prefix prefix-length",
	"ip-services":   "name port address vrf disabled",
	"health-v7":     "name value type status state",
	"packages":      "name version build-time",
	"active-users":  "name via address when since",
	"users":         "comment name group address last-logged-in disabled",
}

var concSettingFields = map[string]string{
	"license":          "software-id nlevel features level expires-at deadline upgradable-to next-renewal-at",
	"aaa":              "use-radius accounting interim-update radius-accounting radius-interim-update",
	"radius-in":        "accept port vrf",
	"dns":              "servers dynamic-servers allow-remote-requests cache-size cache-used",
	"mac-telnet":       "allowed-interface-list",
	"mac-winbox":       "allowed-interface-list",
	"neighbors":        "discover-interface-list",
	"bandwidth-server": "enabled authenticate",
	"proxy":            "enabled port",
	"socks":            "enabled port",
	"upnp":             "enabled allow-disable-external-interface show-dummy-rule",
	"resources": "uptime cpu cpu-count cpu-frequency cpu-load free-memory total-memory free-hdd-space total-hdd-space " +
		"write-sect-since-reboot write-sect-total bad-blocks architecture-name board-name version build-time factory-software",
	"board": "routerboard model serial-number factory-firmware current-firmware upgrade-firmware",
	"clock": "date time time-zone-name gmt-offset",
	"ntp": "enabled mode status primary-ntp secondary-ntp servers active-server " +
		"last-update-from last-update-before last-adjustment synced-server synced-stratum system-offset freq-drift",
}

func ParseConcentratorOutput(name, raw string, at time.Time) ([]equipment.PPReadRow, equipment.Code) {
	if fields := concDetailFields[name]; fields != "" {
		return concDetailRows(name, raw, fields)
	}
	if fields := concSettingFields[name]; fields != "" {
		return concSettingsRows(name, raw, fields, at)
	}
	switch name {
	case "radius-list":
		return ParseRadiusServers(raw)
	case "radius-config-list":
		return parseLiveRadiusServers(raw)
	case "radius-live":
		return concRadiusCounterRows(raw, "server-id=", concRadiusID)
	case "snmp":
		settings, code := ParseSNMPSettings(raw)
		return []equipment.PPReadRow{{Kind: name, Conc: &settings}}, code
	case "health-v6":
		return concLegacySensors(raw)
	case "radius-status":
		return concCounterRows(raw)
	case "route-count", "ipv6-used":
		return concTotal(name, raw)
	case "ipv4-used":
		return concPoolCounts(raw)
	case "pool-profiles":
		return concPoolProfiles(raw)
	default:
		return concInventoryOutput(name, raw)
	}
}

func concSettingsRows(name, raw, fields string, at time.Time) ([]equipment.PPReadRow, equipment.Code) {
	values := concSettings(raw, fields)
	if len(values) == 0 {
		return nil, equipment.Partial
	}
	switch name {
	case "clock":
		addClockDifference(values, at)
	case "resources":
		uptime := pppoeparse.ParsePPDuration(values["uptime"])
		if uptime.Known && !at.IsZero() {
			values["reboot-at"] = equipment.PPTime(at.Add(-time.Duration(uptime.Min)))
		}
	}
	return []equipment.PPReadRow{concRow(name, values)}, equipment.OK
}

func concDetailRows(name, raw, fields string) ([]equipment.PPReadRow, equipment.Code) {
	records := concRecords(raw, fields)
	var rows []equipment.PPReadRow
	for _, record := range records {
		if name == "ip-services" && strings.Contains(record.flags, "D") {
			continue
		}
		if len(record.fields) == 0 {
			return nil, equipment.Partial
		}
		// ignored: retain an explicit disabled field even when its value is empty.
		if _, found := record.fields["disabled"]; !found {
			record.fields["disabled"] = concFlag(record.flags, "X")
		}
		if name == "default-route" || strings.HasPrefix(name, "routes-") {
			record.fields["active"] = concFlag(record.flags, "A")
		}
		if name == "ip-services" {
			addServiceExposure(record.fields)
		}
		if name == "ipv4-pools" {
			if size := pppoeparse.PPPoolSize(record.fields["ranges"]); size != nil {
				record.fields["size"] = strconv.FormatUint(*size, 10)
			}
		}
		appendInventoryFlags(name, record)
		rows = append(rows, concRow(name, record.fields))
	}
	if len(records) == 0 && !concEmptyTable(raw) {
		return nil, equipment.Partial
	}
	return rows, equipment.OK
}

func appendInventoryFlags(name string, record concRecord) {
	switch name {
	case "address-list", "dhcp-leases", "dhcp6-bindings":
		if record.fields["dynamic"] == "" {
			record.fields["dynamic"] = concFlag(record.flags, "D")
		}
	case "history":
		record.fields["undoable"] = concFlag(record.flags, "U")
	case "ethernet":
		record.fields["running"] = concFlag(record.flags, "R")
	}
}

func addServiceExposure(fields map[string]string) {
	if fields["disabled"] == "yes" {
		return
	}
	address := fields["address"]
	if address == "" || address == "0.0.0.0/0" || address == "::/0" {
		fields["open"] = "yes"
	}
}

func addClockDifference(values map[string]string, at time.Time) {
	offset := values["gmt-offset"]
	if len(offset) == 9 && strings.HasSuffix(offset, ":00") {
		offset = offset[:6]
	}
	for _, layout := range []string{"Jan/02/2006 15:04:05 -07:00", "2006-01-02 15:04:05 -07:00"} {
		input := strings.ToLower(values["date"]) + " " + values["time"] + " " + offset
		if sampled, err := time.Parse(layout, input); err == nil {
			values["sampled-at"] = at.UTC().Format(time.RFC3339Nano)
			values["router-at"] = sampled.Format(time.RFC3339)
			values["difference"] = strconv.FormatInt(int64(sampled.Sub(at).Round(time.Second)/time.Second), 10)
			return
		}
	}
}
