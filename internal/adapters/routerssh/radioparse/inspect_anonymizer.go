package radioparse

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"infradesktop/internal/modules/equipment"
)

var (
	inspectColon       = regexp.MustCompile(`^([ \t]*)([A-Za-z][A-Za-z0-9 -]{0,48}):[ \t]*(.*)$`)
	inspectHealthTable = regexp.MustCompile(`^\s*[0-9]+\s+(temperature|voltage|cpu-temperature|board-temperature)` +
		`\s+(-?[0-9]+(?:\.[0-9]+)?)\s+([CV])\s*$`)
	inspectRadiusFlag  = regexp.MustCompile(`^\s{0,3}([0-9]+)\s+(?:([A-Z]+)\s+)?\S`)
	inspectRow         = regexp.MustCompile(`^[ \t]*[0-9]{1,4}(?:[ \t]+[A-Z*]+)?[ \t]+`)
	inspectNum         = regexp.MustCompile(`^-?[0-9]{1,12}(?:\.[0-9]{1,6})?(?:[%CFV]| ?(?:MiB|KiB|GiB|MHz|GHz|Mbps|mbps|dBm|dB))?$`)
	inspectUptime      = regexp.MustCompile(`^(?:[0-9]{1,8}[wdhms]){1,5}$`)
	inspectVersion     = regexp.MustCompile(`^(?:(?:XM|XW)\.v)?[0-9]{1,2}\.[0-9]{1,2}(?:\.[0-9]{1,2})?(?: \((?:stable|long-term|testing)\))?$`)
	inspectResourceCPU = regexp.MustCompile(
		`^(ARM(?:64|v[5-9])?|MIPS(?:BE|LE)?|PPC|TILE|x86(?:_64)?|Intel(?:\(R\))? [A-Za-z0-9 .()@-]{1,48})$`,
	)
	inspectResourceBoard = regexp.MustCompile(`^(?:RB[0-9A-Za-z+/-]{1,32}|CHR|x86|RouterBOARD)$`)
	inspectResourceBuild = regexp.MustCompile(
		`^(?:[A-Z][a-z]{2}/[0-9]{2}/[0-9]{4}|[0-9]{4}-[0-9]{2}-[0-9]{2}) [0-9]{2}:[0-9]{2}:[0-9]{2}$`,
	)
	inspectAssignments = regexp.MustCompile(`(?:^|[ \t,])([A-Za-z0-9_.-]+)=("(?:\\.|[^"\\])*"|[^" \t,]*)`)
)

type inspectAliases struct {
	byValue map[string]string
	counts  map[string]int
}

func AnonymizeInspectProbe(name, raw string) string {
	a := inspectAliases{byValue: map[string]string{}, counts: map[string]int{}}
	switch name {
	case "wstalist":
		return a.stations(raw)
	case "wom":
		return a.wom(raw)
	case "status":
		return a.airStatus(raw)
	case "radius-flags":
		return inspectRadiusFlags(raw)
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n")
	for i, line := range lines {
		if name == "health" {
			if fields := inspectHealthTable.FindStringSubmatch(line); fields != nil {
				// The table has no key/value delimiters. Only known numeric sensors are safe here.
				lines[i] = fields[1] + ": " + fields[2] + fields[3]
				continue
			}
		}
		lines[i] = a.routerLine(line)
	}
	return strings.Join(lines, "\n")
}

func inspectRadiusFlags(raw string) string {
	var rows []string
	for _, line := range strings.Split(raw, "\n") {
		if record := inspectRadiusFlag.FindStringSubmatch(line); record != nil {
			rows = append(rows, record[1]+": disabled="+strconv.FormatBool(strings.Contains(record[2], "X")))
		}
	}
	return strings.Join(rows, "\n")
}

func (a inspectAliases) routerLine(line string) string {
	switch line {
	case "L07-CPU-BEFORE", "L07-INTERFACES", "L07-MONITORS", "L07-CPU-DURING",
		"L07-CLIENTS", "L07-CPU-AFTER", "L07-HEALTH", "L07-DONE":
		return line
	}
	if strings.HasPrefix(line, "L07-INTERFACE=") {
		return "L07-INTERFACE=" + a.value("interface", strings.TrimPrefix(line, "L07-INTERFACE="))
	}
	if fields := inspectColon.FindStringSubmatch(line); fields != nil {
		return fields[1] + a.field(fields[2], fields[3], ": ")
	}
	if strings.Contains(line, ";;;") {
		return ";;; [omitido]"
	}
	return a.assignments(line, " ", inspectRow.FindString(line))
}

func (a inspectAliases) airStatus(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n")
	for i, line := range lines {
		if radioProcFooter.MatchString(line) {
			continue
		}
		lines[i] = a.assignments(line, ",", "")
	}
	return strings.Join(lines, "\n")
}

func (a inspectAliases) assignments(line, delimiter, prefix string) string {
	var fields []string
	for _, pair := range inspectAssignments.FindAllStringSubmatch(line, -1) {
		if field := a.field(pair[1], pair[2], "="); field != "" {
			fields = append(fields, field)
		}
	}
	if len(fields) == 0 {
		return ""
	}
	return prefix + strings.Join(fields, delimiter)
}

func (a inspectAliases) field(key, raw, separator string) string {
	canonical := strings.ToLower(key)
	if value := a.value(canonical, raw); value != "" {
		return key + separator + value
	}
	if inspectKnownField(canonical) {
		return key + separator + "[anonimizado]"
	}
	return ""
}

func (a inspectAliases) value(key, raw string) string {
	value := strings.Trim(strings.TrimSpace(raw), `"`)
	var kind string
	switch key {
	case "name", "user", "login", "username", "radio-name", "identity", "devicename", "device name", "ssid", "essid",
		"interface", "master-interface", "service-name", "default-name", "ap-name", "security-profile":
		kind = "nome"
	case "mac", "mac-address", "caller-id", "bssid", "apmac", "deviceid":
		kind = "mac"
	case "address", "last-ip", "ip", "deviceip", "lanipaddress", "wlanipaddress":
		kind = "ip"
	case "serial-number", "serial":
		kind = "serial"
	case "mrru":
		if value == "disabled" || inspectNum.MatchString(value) {
			return value
		}
		return ""
	case "country", "authentication-types", "wds-mode", "max-station-count", "antenna-gain", "distance":
		return inspectRadioConfigValue(key, value)
	default:
		return inspectPublicValue(key, value)
	}
	if value == "" {
		return ""
	}
	return a.alias(kind, value)
}

func (a inspectAliases) alias(kind, value string) string {
	if mac, ok := equipment.RadioMAC(value); ok {
		kind, value = "mac", mac
	} else if ip, err := netip.ParseAddr(value); err == nil {
		kind, value = "ip", ip.String()
	}
	key := kind + "\x00" + value
	if previous, ok := a.byValue[key]; ok {
		return previous
	}
	a.counts[kind]++
	n := a.counts[kind]
	switch kind {
	case "mac":
		a.byValue[key] = fmt.Sprintf("02:00:00:00:%02X:%02X", (n>>8)&255, n&255)
	case "ip":
		a.byValue[key] = fmt.Sprintf("198.18.%d.%d", n/254%256, n%254+1)
	default:
		a.byValue[key] = fmt.Sprintf("%s%02d", kind, n)
	}
	return a.byValue[key]
}

func inspectPublicValue(key, value string) string {
	switch key {
	case "version", "factory-software":
		if inspectVersion.MatchString(value) {
			return value
		}
	case "firmwareversion":
		return inspectAirFirmware(value)
	case "uptime", "last-activity", "wlanuptime":
		if inspectUptime.MatchString(value) || inspectNum.MatchString(value) {
			return value
		}
	case "memtotal", "memfree", "cpu-load", "cpu-count", "cpu-frequency", "free-memory", "total-memory", "free-hdd-space",
		"total-hdd-space", "bad-blocks", "voltage", "temperature", "signal-strength", "tx-signal-strength", "signal",
		"noise", "noise-floor", "ccq", "tx-ccq", "rx-ccq", "tx-rate", "rx-rate", "signalstrength",
		"txrate", "rxrate", "cpuusage", "frequency", "mtu", "actual-mtu", "connected",
		"max-mtu", "max-mru", "registered-clients", "overall-tx-ccq", "chains", "chain0signal", "chain1signal", "freq", "chanbw",
		"wlantxrate", "wlanrxrate", "rx bytes", "tx bytes", "rx packets", "tx packets", "tx retries", "tx failed":
		if inspectNum.MatchString(value) {
			return value
		}
	case "channel", "channel-width":
		if inspectChannel.MatchString(value) {
			return value
		}
	case "mode", "wlanopmode", "cpenetmode", "status", "wireless-protocol", "service", "type", "band":
		return inspectPublicEnum(value)
	case "model", "platform":
		if inspectModel.MatchString(value) {
			return value
		}
	case "disabled", "running", "dynamic", "authorized", "authenticated", "wds", "bridge":
		return inspectPublicEnum(value)
	default:
		return inspectResourceValue(key, value)
	}
	return ""
}

func inspectResourceValue(key, value string) string {
	switch key {
	case "lanspeed":
		if airOSLAN(value) != "" {
			return value
		}
	case "build-time":
		if inspectResourceBuild.MatchString(value) {
			return value
		}
	case "cpu":
		if inspectResourceCPU.MatchString(value) {
			return value
		}
	case "architecture-name":
		switch value {
		case "arm", "arm64", "mipsbe", "mmips", "smips", "tile", "powerpc", "x86", "x86_64":
			return value
		}
	case "write-sect-since-reboot", "write-sect-total":
		// ignored: retain the original decimal representation after validating its bounds.
		if _, err := strconv.ParseUint(value, 10, 64); err == nil {
			return value
		}
	case "board-name":
		if inspectResourceBoard.MatchString(value) || inspectModel.MatchString(value) {
			return value
		}
	}
	return ""
}

func inspectAirFirmware(value string) string {
	if parts := inspectAirVersion.FindStringSubmatch(value); len(parts) == 3 {
		return parts[1] + ".v" + parts[2]
	}
	return ""
}

var inspectAirVersion = regexp.MustCompile(`^(XM|XW)\.(?:[a-z0-9]{1,12}\.)?v([0-9]{1,2}\.[0-9]{1,2}\.[0-9]{1,2})\b`)
var inspectChannel = regexp.MustCompile(`^[0-9]{1,5}(?:[/+][0-9]{1,5}){0,2}(?:[/a-zA-Z]{1,8})?(?:MHz)?$`)
var inspectModel = regexp.MustCompile(
	`^(?:RB(?:911|912)(?:G|U)?(?:-[25]H[nN][dD])?(?:-[A-Z]{2})?|` +
		`[Rr]outer[Bb][Oo][Aa][Rr][Dd]|[xX][mMwW]|[Ww][Oo][Mm])$`,
)

var (
	inspectCountry   = regexp.MustCompile(`^[a-z0-9][a-z0-9 ._-]{1,39}$`)
	inspectAuthTypes = regexp.MustCompile(`^(?:(?:wpa2?-(?:psk|eap))(?:[;,](?:wpa2?-(?:psk|eap)))*)?$`)
)

// inspectRadioConfigValue keeps only public configuration values of the AP
// (L-RADIO-CFG); anything else, including any key material, is dropped.
func inspectRadioConfigValue(key, value string) string {
	switch key {
	case "country":
		if inspectCountry.MatchString(value) {
			return value
		}
	case "authentication-types":
		if value != "" && inspectAuthTypes.MatchString(value) {
			return value
		}
	case "wds-mode":
		switch value {
		case "disabled", "static", "dynamic", "static-mesh", "dynamic-mesh":
			return value
		}
	case "distance":
		if value == "dynamic" || value == "indoors" || inspectNum.MatchString(value) {
			return value
		}
	case "max-station-count", "antenna-gain":
		if inspectNum.MatchString(value) {
			return value
		}
	}
	return ""
}

func inspectPublicEnum(v string) string {
	switch v {
	case "yes", "no", "true", "false", "ap-bridge", "bridge", "station", "station-bridge", "station-wds",
		"running-ap", "connected-to-ess", "disconnected", "sta", "pppoe", "ether", "wlan", "vlan", "nv2",
		"802.11", "nstreme", "router", "soho", "5ghz-a/n", "5ghz-onlyn", "2ghz-b/g/n", "2ghz-onlyn",
		"dynamic-keys", "static-keys-required", "static-keys-optional", "none", "indoors":
		return v
	}
	return ""
}

func (a inspectAliases) stations(raw string) string {
	var rows []map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &rows) != nil {
		return ""
	}
	safe := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		fields := map[string]string{}
		for _, key := range []string{"mac", "name", "signal", "noise", "txrate", "rxrate", "ccq", "uptime"} {
			if rawValue, ok := row[key]; ok {
				fields[key] = "[anonimizado]"
				if value := a.value(key, string(rawValue)); value != "" {
					fields[key] = value
				}
			}
		}
		safe = append(safe, fields)
	}
	body, err := json.MarshalIndent(safe, "", "  ")
	if err != nil {
		return ""
	}
	return string(body)
}

var womEndpoint = regexp.MustCompile(`^(Station |Connected to |[ \t]*addr )([0-9a-fA-F:]{17})(?: \(on ([^\r\n]+)\))?$`)
var womInterface = regexp.MustCompile(`^([ \t]*Interface )([^\r\n]+)$`)

func (a inspectAliases) wom(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n")
	for i, line := range lines {
		lines[i] = a.womLine(line)
	}
	return strings.Join(lines, "\n")
}

func (a inspectAliases) womLine(line string) string {
	if fields := womEndpoint.FindStringSubmatch(line); fields != nil {
		out := fields[1] + a.alias("mac", fields[2])
		if fields[3] != "" {
			out += " (on " + a.womInterfaceName(fields[3]) + ")"
		}
		return out
	}
	if fields := womInterface.FindStringSubmatch(line); fields != nil {
		return fields[1] + a.womInterfaceName(fields[2])
	}
	if strings.HasPrefix(line, "phy#") && inspectNum.MatchString(strings.TrimPrefix(line, "phy#")) {
		return line
	}
	if signal := inspectWOMSignal.FindString(strings.TrimRight(line, " \t")); signal != "" {
		return signal
	}
	if radioProcFooter.MatchString(line) || womRate.MatchString(line) {
		// Keep only the matched rate prefix so a trailing string cannot pass through.
		if rate := womRate.FindString(line); rate != "" {
			return rate
		}
		return line
	}
	return a.routerLine(line)
}

// wlan0 is the literal interface selected by the fixed WOM command and parser.
func (a inspectAliases) womInterfaceName(value string) string {
	if value == "wlan0" {
		return value
	}
	return a.alias("nome", value)
}

var inspectWOMSignal = regexp.MustCompile(`^[ 	]*signal:[ 	]*-?[0-9]{1,3} dBm(?:[ 	]+\[-?[0-9]{1,3}(?:, ?-?[0-9]{1,3}){0,3}\])?$`)
