package deviceparse

import (
	"strconv"
	"strings"

	"infradesktop/internal/modules/equipment"
)

func concCounterRows(raw string) ([]equipment.PPReadRow, equipment.Code) {
	return concRadiusCounterRows(raw, "server-number=", concNumber)
}

func concRadiusCounterRows(raw, separator string, validID func(string) bool) ([]equipment.PPReadRow, equipment.Code) {
	const counters = "pending requests accepts rejects resends timeouts bad-replies last-request-rtt"
	var rows []equipment.PPReadRow
	for _, section := range strings.Split(raw, separator)[1:] {
		id, body, ok := strings.Cut(section, "\n")
		id = strings.TrimSpace(id)
		fields := concSettings(body, counters)
		if !ok || !validID(id) || len(fields) == 0 {
			return nil, equipment.Partial
		}
		row := concRow("radius-counter", fields)
		row.RowID = id
		rows = append(rows, row)
	}
	if len(rows) == 0 && strings.TrimSpace(raw) != "" {
		return nil, equipment.Partial
	}
	return rows, equipment.OK
}

func concTotal(name, raw string) ([]equipment.PPReadRow, equipment.Code) {
	value := strings.TrimSpace(raw)
	if !concNumber(value) {
		return nil, equipment.Partial
	}
	return []equipment.PPReadRow{concRow(name, map[string]string{"count": value})}, equipment.OK
}

func concNumber(value string) bool {
	// ignored: validate bounds and representation without normalizing the count.
	_, err := strconv.ParseUint(value, 10, 64)
	return err == nil
}

func concPoolCounts(raw string) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	for _, entry := range strings.Split(raw, "pool=")[1:] {
		name, count, ok := strings.Cut(strings.TrimSpace(entry), "\n")
		count = strings.TrimSpace(count)
		if !ok || strings.TrimSpace(name) == "" || !concNumber(count) {
			return nil, equipment.Partial
		}
		rows = append(rows, concRow("ipv4-used", map[string]string{"name": strings.TrimSpace(name), "count": count}))
	}
	if len(rows) == 0 && strings.TrimSpace(raw) != "" {
		return nil, equipment.Partial
	}
	return rows, equipment.OK
}

func concPoolProfiles(raw string) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, pool, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if !ok {
			return nil, equipment.Partial
		}
		if pool != "" {
			rows = append(rows, concRow("pool-profile", map[string]string{"name": name, "pool": pool}))
		}
	}
	return rows, equipment.OK
}

func concLegacySensors(raw string) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || !concSensorName.MatchString(key) || strings.TrimSpace(value) == "" {
			return nil, equipment.Partial
		}
		rows = append(rows, concRow("health-v7", legacySensorFields(key, strings.TrimSpace(value))))
	}
	return rows, equipment.OK
}
