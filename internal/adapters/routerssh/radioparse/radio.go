package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Executed on the real P02 v6 before integration. No user text is interpolated.
const RadioAPCommand = (":put \"L07-CPU-BEFORE\"; /system resource print; :put \"L07-INTERFACES\"; /int" +
	"erface wireless print detail without-paging; :put \"L07-MONITORS\"; :foreach w" +
	" in=[/interface wireless find] do={:put (\"L07-INTERFACE=\" . [/interface wire" +
	"less get $w name]); /interface wireless monitor $w once}; :put \"L07-CPU-DURIN" +
	"G\"; :put (\"cpu-load=\" . [/system resource get cpu-load]); :put \"L07-CLIENT" +
	"S\"; /interface wireless registration-table print stats detail without-paging;" +
	" :put \"L07-CPU-AFTER\"; :put (\"cpu-load=\" . [/system resource get cpu-load]" +
	"); :put \"L07-HEALTH\"; :do {/system health print} on-error={}; :put \"\"; :put \"L07-DONE\"")
const RadioAirOSCommand = `mca-status; printf '\n'; ` + radioAirOSNetworkMode + `; cat /proc/uptime`
const RadioWOMCommand = `iw dev; iw dev wlan0 link; iw dev wlan0 station dump; cat /proc/uptime`

var radioAssignment = regexp.MustCompile(`([A-Za-z0-9_-]+)=("(?:\\.|[^"\\])*"|[^\s]+)`)

// RouterOS print detail aligns record indexes in the first three columns.
// Continuations are indented further and can themselves start with a number
// when strength-at-rates wraps between HT40- and its numeric suffix.
var radioRecord = regexp.MustCompile(`^[ \t]{0,2}[0-9]+\s`)
var radioNumber = regexp.MustCompile(`^(-?[0-9]+(?:\.[0-9]+)?)`)
var womSignal = regexp.MustCompile(`(?m)^\s*signal:\s*(-?[0-9]+)(?:\s+dBm)?\s*(?:\[([^\]]+)\])?`)
var womRate = regexp.MustCompile(`(?m)^\s*(tx|rx) bitrate:\s*([0-9.]+) MBit/s`)
var radioColonKey = regexp.MustCompile(`^[a-z][a-z-]*$`)
var radioProcFooter = regexp.MustCompile(`(?:^|\n)[0-9]+(?:\.[0-9]+)? [0-9]+(?:\.[0-9]+)?\s*$`)

type radioRecordRow struct {
	flags  string
	fields map[string]string
}

func radioRecords(text string) ([]map[string]string, bool) {
	rows, ok := radioFlaggedRecords(text)
	if !ok {
		return nil, false
	}
	out := make([]map[string]string, len(rows))
	for i, row := range rows {
		out[i] = row.fields
	}
	return out, true
}

func radioFlaggedRecords(text string) ([]radioRecordRow, bool) {
	var records []radioRecordRow
	var bodies []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "Flags:") {
			continue
		}
		if radioRecord.MatchString(line) {
			records = append(records, radioRecordRow{flags: parseRadioRecordFlags(line)})
			bodies = append(bodies, line)
			continue
		}
		if len(bodies) == 0 {
			return nil, false
		}
		bodies[len(bodies)-1] += " " + strings.TrimSpace(line)
	}
	for i, body := range bodies {
		fields, ok := parseRadioRecordFields(body)
		if !ok {
			return nil, false
		}
		records[i].fields = fields
	}
	return records, true
}

func parseRadioRecordFlags(line string) string {
	loc := radioRecord.FindStringIndex(line)
	if loc == nil {
		return ""
	}
	var flags strings.Builder
	for _, field := range strings.Fields(line[loc[1]:]) {
		if strings.HasPrefix(field, ";;;") || strings.ContainsRune(field, '=') || !isRadioFlagToken(field) {
			break
		}
		flags.WriteString(field)
	}
	return flags.String()
}

func isRadioFlagToken(token string) bool {
	for i := 0; i < len(token); i++ {
		if token[i] < 'A' || token[i] > 'Z' {
			return false
		}
	}
	return token != ""
}

func parseRadioRecordFields(text string) (map[string]string, bool) {
	fields := map[string]string{}
	for _, match := range radioAssignment.FindAllStringSubmatch(text, -1) {
		// ignored: only duplicate key presence matters, not previous value
		if _, exists := fields[match[1]]; exists {
			return nil, false
		}
		value := match[2]
		if strings.HasPrefix(value, `"`) {
			value = unquoteRouterOS(value)
		}
		fields[match[1]] = value
	}
	return fields, true
}

func unquoteRouterOS(raw string) string {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return raw
	}
	inner := raw[1 : len(raw)-1]
	if !strings.ContainsRune(inner, '\\') {
		return inner
	}
	buf := make([]byte, 0, len(inner))
	for i := 0; i < len(inner); i++ {
		if inner[i] != '\\' || i+1 >= len(inner) {
			buf = append(buf, inner[i])
			continue
		}
		b, step := decodeRouterOSEscape(inner[i+1:])
		buf = append(buf, b...)
		i += step
	}
	if !utf8.Valid(buf) {
		return inner
	}
	return string(buf)
}

func decodeRouterOSEscape(rest string) ([]byte, int) {
	if b, ok := routerOSSimpleEscape(rest[0]); ok {
		return []byte{b}, 1
	}
	if len(rest) >= 2 {
		if hi, ok1 := hexNibble(rest[0]); ok1 {
			if lo, ok2 := hexNibble(rest[1]); ok2 {
				return []byte{(hi << 4) | lo}, 2
			}
		}
	}
	return []byte{'\\', rest[0]}, 1
}

func routerOSSimpleEscape(c byte) (byte, bool) {
	switch c {
	case '\\', '"', '$', '?':
		return c, true
	case 'a':
		return '\a', true
	case 'b':
		return '\b', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	case 'v':
		return '\v', true
	default:
		return 0, false
	}
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}
func radioColon(text string) map[string]string {
	fields := map[string]string{}
	key := ""
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if k, v, found := strings.Cut(trim, ":"); found && radioColonKey.MatchString(k) {
			key = k
			fields[k] = strings.TrimSpace(v)
		} else if key != "" && trim != "" {
			fields[key] += trim
		}
	}
	return fields
}
func radioMetric(raw, name, unit, direction string, divisor float64) (equipment.RadioMetric, bool) {
	return radioMetricWithMax(raw, name, unit, direction, divisor, 100)
}

func radioMetricWithMax(raw, name, unit, direction string, divisor, maxPercent float64) (equipment.RadioMetric, bool) {
	m := equipment.RadioMetric{Name: name, Unit: unit, Direction: direction}
	match := radioNumber.FindStringSubmatch(raw)
	if len(match) != 2 {
		return m, false
	}
	n, err := strconv.ParseFloat(match[1], 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return m, false
	}
	m.Value = n / divisor
	if !validRadioMetricValue(name, unit, m.Value, maxPercent) {
		return m, false
	}
	return m, true
}

func validRadioMetricValue(name, unit string, value, maxPercent float64) bool {
	switch unit {
	case "dBm":
		if strings.HasPrefix(name, "power_") {
			return value >= -30 && value <= 70
		}
		return value >= -150 && value <= 0
	case "%":
		return value >= 0 && value <= maxPercent
	default:
		return value >= 0
	}
}

type radioMetricSpec struct {
	key, name, unit, direction string
	divisor                    float64
}

func addRadioMetric(out *[]equipment.RadioMetric, fields map[string]string, spec radioMetricSpec) bool {
	return addRadioMetricWithMax(out, fields, spec, 100)
}

func addRadioMetricWithMax(
	out *[]equipment.RadioMetric, fields map[string]string, spec radioMetricSpec, maxPercent float64,
) bool {
	key, name, unit, direction, divisor := spec.key, spec.name, spec.unit, spec.direction, spec.divisor
	text, exists := fields[key]
	if !exists || text == "" {
		return true
	}
	m, valid := radioMetricWithMax(text, name, unit, direction, divisor, maxPercent)
	if !valid {
		return false
	}
	*out = append(*out, m)
	return true
}

func PartialReading(reason string, size int) (*equipment.RadioReading, equipment.Code) {
	return &equipment.RadioReading{Failure: &equipment.RadioFailure{Reason: reason, Bytes: size}}, equipment.Partial
}
