package deviceparse

import (
	"strconv"
	"strings"

	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
)

// The singleton voltage path reports v6 tenths of a volt. The v7 fallback
// reports volts, so mark the source without another version lookup.
var ConcSummaryCommand = `:put ("R\tcpu-load\t=".[/system resource get cpu-load]); ` +
	`:put ("R\tfree-memory\t=".[/system resource get free-memory]); ` +
	`:put ("R\ttotal-memory\t=".[/system resource get total-memory]); ` + deviceHealthReadings("~")

func ParseConcSummary(raw string) ([]equipment.PPReadRow, equipment.Code) {
	allowed := concFieldSet("cpu-load free-memory total-memory temperature voltage")
	fields := make(map[string]string, len(allowed))
	for _, line := range routeros.Lines(raw) {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 || parts[0] != "R" || !allowed[parts[1]] || fields[parts[1]] != "" || parts[2] == "" {
			return nil, equipment.Partial
		}
		fields[parts[1]] = parts[2]
	}
	if len(fields) != len(allowed) {
		return nil, equipment.Partial
	}
	cpu, free, total := deviceNumber(fields["cpu-load"]), deviceNumber(fields["free-memory"]), deviceNumber(fields["total-memory"])
	if cpu == nil || *cpu > 100 || free == nil || total == nil || *total == 0 || *free > *total {
		return nil, equipment.Partial
	}
	resources := map[string]string{
		"cpu": strconv.FormatUint(*cpu, 10), "free-memory": strconv.FormatUint(*free, 10),
		"total-memory": strconv.FormatUint(*total, 10),
	}
	rows := []equipment.PPReadRow{concRow("summary", resources)}
	return appendConcSummarySensors(rows, fields), equipment.OK
}

func appendConcSummarySensors(rows []equipment.PPReadRow, fields map[string]string) []equipment.PPReadRow {
	voltage := fields["voltage"]
	var volts *float64
	if legacy, ok := strings.CutPrefix(voltage, "~"); ok {
		volts = operationalVoltage("="+legacy, "6.")
	} else {
		volts = operationalVoltage(voltage, "")
	}
	for _, sensor := range []struct {
		name  string
		value *float64
	}{
		{"temperature", parseHealthMetric(fields["temperature"], "C", -100, 200, false)},
		{"voltage", volts},
	} {
		if sensor.value != nil {
			rows = append(rows, concRow("health-v7", map[string]string{
				"name": sensor.name, "value": strconv.FormatFloat(*sensor.value, 'f', -1, 64),
			}))
		}
	}
	return rows
}
