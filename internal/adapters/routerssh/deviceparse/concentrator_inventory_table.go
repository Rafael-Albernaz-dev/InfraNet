package deviceparse

import (
	"regexp"
	"strings"

	"infradesktop/internal/modules/equipment"
)

var concTableIndex = regexp.MustCompile(`^\s{0,4}[0-9]+[ \t]+`)
var concHistoryFlags = regexp.MustCompile(`^([URF]+)(?:[ \t]+|$)`)
var concTableGap = regexp.MustCompile(`\s{2,}`)

func concHistoryTable(raw string) ([]equipment.PPReadRow, equipment.Code) {
	var rows []equipment.PPReadRow
	for _, line := range strings.Split(raw, "\n") {
		body, flags := historyBody(line)
		if concEmptyTable(body) || strings.HasPrefix(body, "ACTION") || strings.HasPrefix(body, "#") {
			continue
		}
		parts := concTableGap.Split(body, 3)
		if len(parts) < 2 || flags == "" && len(parts) < 3 {
			// Some policies wrap onto a single continuation line beneath their rule.
			continue
		}
		fields := map[string]string{"action": parts[0], "by": parts[1], "undoable": concFlag(flags, "U")}
		if len(parts) == 3 {
			fields["policy"] = parts[2]
		}
		rows = append(rows, concRow("history", fields))
	}
	return rows, equipment.OK
}

func historyBody(line string) (body, flags string) {
	body = strings.TrimSpace(line)
	if prefix := concTableIndex.FindStringIndex(body); prefix != nil {
		body = body[prefix[1]:]
	}
	if match := concHistoryFlags.FindStringSubmatch(body); match != nil {
		return strings.TrimSpace(body[len(match[0]):]), match[1]
	}
	return body, ""
}

var historyTime = regexp.MustCompile(`(?:^|[ \t])time=([0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2})`)

func concHistoryDetail(raw string) ([]equipment.PPReadRow, equipment.Code) {
	allowed := concFieldSet("action by policy time")
	var rows []equipment.PPReadRow
	for _, line := range strings.Split(raw, "\n") {
		body, flags := historyBody(line)
		if strings.HasPrefix(body, "action=") {
			fields := map[string]string{"undoable": concFlag(flags, "U")}
			rows = append(rows, concRow("history", fields))
		}
		if len(rows) == 0 {
			continue
		}
		fields := rows[len(rows)-1].Conc.Fields
		appendConcProperties(fields, body, allowed)
		if matched := historyTime.FindStringSubmatch(body); matched != nil {
			fields["time"] = matched[1]
		}
	}
	if len(rows) == 0 && !concEmptyTable(raw) {
		return nil, equipment.Partial
	}
	return rows, equipment.OK
}

func concSSHSummary(raw string) ([]equipment.PPReadRow, equipment.Code) {
	keys := []string{"user", "bits", "key-owner"}
	var rows []equipment.PPReadRow
	for _, line := range strings.Split(raw, "\n") {
		if header := sshKeyHeader(line); len(header) > 0 {
			keys = header
			continue
		}
		cut := concTableIndex.FindStringIndex(line)
		if cut == nil {
			continue
		}
		fields := sshKeyTableFields(line[cut[1]:], keys)
		if fields["user"] == "" {
			return nil, equipment.Partial
		}
		rows = append(rows, concRow("ssh-keys", fields))
	}
	return rows, equipment.OK
}

func sshKeyHeader(line string) []string {
	header := strings.ToLower(strings.TrimSpace(line))
	header = strings.TrimSpace(strings.TrimPrefix(header, "columns:"))
	header = strings.TrimSpace(strings.TrimPrefix(header, "#"))
	keys := strings.FieldsFunc(header, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
	if len(keys) < 2 || keys[0] != "user" {
		return nil
	}
	return keys
}

func sshKeyTableFields(body string, keys []string) map[string]string {
	parts := concTableGap.Split(strings.TrimSpace(body), len(keys))
	if len(parts) <= 1 {
		parts = strings.Fields(body)
	}
	out := make(map[string]string)
	for i := 0; i < min(len(keys), len(parts)); i++ {
		switch keys[i] {
		case "user", "type", "key-type", "bits", "key-owner", "comment":
			out[keys[i]] = parts[i]
		}
	}
	return out
}
