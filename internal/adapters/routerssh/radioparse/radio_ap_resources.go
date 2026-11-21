package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"strconv"
	"strings"
)

func addAPResources(reading *equipment.RadioReading, resource map[string]string) {
	appendAPResource(reading, "cpu", "%", float64(reading.CPU[0]))
	free, freeOK := resourceBytes(resource["free-memory"])
	total, totalOK := resourceBytes(resource["total-memory"])
	if freeOK && totalOK && total > 0 && free <= total {
		appendAPResource(reading, "memory", "%", (total-free)*100/total)
	}
}

func appendAPResource(reading *equipment.RadioReading, name, unit string, value float64) {
	reading.Metrics = append(reading.Metrics, equipment.RadioMetric{
		Name: name, Unit: unit, Value: value,
	})
}

func resourceBytes(raw string) (float64, bool) {
	units := []string{"TiB", "GiB", "MiB", "KiB", "B"}
	for i, unit := range units {
		number, found := strings.CutSuffix(raw, unit)
		if found {
			value, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
			return value * float64(uint64(1)<<(10*(len(units)-i-1))), err == nil && value >= 0
		}
	}
	return 0, false
}

func radioAPSections(text string) ([]string, bool) {
	if strings.Contains(text, "\nL07-HEALTH\n") {
		markers := append(append([]string{}, radioAPMarkers[:6]...), "L07-HEALTH", "L07-DONE")
		return radioMarkerSections(text, markers)
	}
	return radioMarkerSections(text, radioAPMarkers)
}

func addAPHealth(reading *equipment.RadioReading, health map[string]string) {
	if temperature, ok := healthValue(health["temperature"], "C"); ok && temperature >= -100 && temperature <= 200 {
		appendAPResource(reading, "temperature", "°C", temperature)
	}
	if voltage, ok := healthValue(health["voltage"], "V"); ok && voltage > 0 && voltage <= 200 {
		appendAPResource(reading, "voltage", "V", voltage)
	}
}

func healthValue(raw, unit string) (float64, bool) {
	value, found := strings.CutSuffix(strings.TrimSpace(raw), unit)
	if !found {
		return 0, false
	}
	number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return number, err == nil
}
