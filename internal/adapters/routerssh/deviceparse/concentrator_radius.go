package deviceparse

import (
	"strconv"
	"strings"

	"infradesktop/internal/modules/equipment"
)

func ParseRadiusServers(raw string) ([]equipment.PPReadRow, equipment.Code) {
	const fields = "service address authentication-port accounting-port timeout comment vrf protocol " +
		"called-id domain certificate radius-auth-configured disabled"
	records := concRecords(raw, fields)
	rows := make([]equipment.PPReadRow, 0, len(records))
	for _, record := range records {
		if record.fields["address"] == "" {
			return nil, equipment.Partial
		}
		// ignored: only presence matters for an explicitly reported disabled flag.
		if _, present := record.fields["disabled"]; !present {
			record.fields["disabled"] = concFlag(record.flags, "X")
		}
		row := concRow("radius-server", record.fields)
		row.RowID = record.index
		rows = append(rows, row)
	}
	if len(rows) == 0 && !concEmptyTable(raw) {
		return nil, equipment.Partial
	}
	return rows, equipment.OK
}

func ParseSNMPSettings(raw string) (equipment.ConcentratorData, equipment.Code) {
	fields := concSettings(raw, "enabled contact location trap-target trap-version trap-generators")
	if fields["enabled"] == "" {
		return equipment.ConcentratorData{}, equipment.Partial
	}
	return equipment.ConcentratorData{Fields: fields}, equipment.OK
}

func concFlag(flags, flag string) string {
	if strings.Contains(flags, flag) {
		return "yes"
	}
	return "no"
}

func concEmptyTable(raw string) bool {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "Flags:") &&
			!strings.HasPrefix(line, "Columns:") && !strings.HasPrefix(line, ";;;") {
			return false
		}
	}
	return true
}

func parseLiveRadiusServers(raw string) ([]equipment.PPReadRow, equipment.Code) {
	header, body, ok := strings.Cut(strings.TrimSpace(raw), "\n")
	idList, identified := strings.CutPrefix(strings.TrimSpace(header), "server-ids=")
	if !identified {
		return nil, equipment.Partial
	}
	if !ok && idList == "" {
		return nil, equipment.OK
	}
	ids := strings.Split(idList, ";")
	rows, code := ParseRadiusServers(body)
	if code != equipment.OK || len(ids) != len(rows) {
		return nil, equipment.Partial
	}
	for i := range rows {
		if !concRadiusID(ids[i]) {
			return nil, equipment.Partial
		}
		rows[i].Conc.Fields["number"] = rows[i].RowID
		rows[i].RowID = ids[i]
	}
	return rows, equipment.OK
}

func concRadiusID(id string) bool {
	digits, ok := strings.CutPrefix(id, "*")
	if !ok {
		return false
	}
	// ignored: only validation is needed; keep the opaque RouterOS ID unchanged.
	_, err := strconv.ParseUint(digits, 16, 64)
	return err == nil
}
