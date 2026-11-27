package deviceparse

import (
	"regexp"
	"strconv"
	"strings"

	"infradesktop/internal/modules/equipment"
)

var concAssignment = regexp.MustCompile(`(?:^|[ \t])([a-z][a-z0-9-]*)=("(?:\\.|[^"\\])*"|[^ \t]*)`)
var concIndex = regexp.MustCompile(`^\s{0,3}([0-9]+)(?:[ \t]+([a-zA-Z*]+))?(?:[ \t]+|$)`)

type concRecord struct {
	fields map[string]string
	flags  string
	index  string
}

func concSettings(raw, fields string) map[string]string {
	allowed := concFieldSet(fields)
	out := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if key, value, ok := strings.Cut(line, ":"); ok && allowed[key] {
			out[key] = strings.TrimSpace(value)
		}
	}
	return out
}

func concFieldSet(fields string) map[string]bool {
	out := make(map[string]bool)
	for _, field := range strings.Fields(fields) {
		out[field] = true
	}
	return out
}

func concRecords(raw, fields string) []concRecord {
	allowed := concFieldSet(fields)
	var rows []concRecord
	for _, text := range strings.Split(raw, "\n") {
		if match := concIndex.FindStringSubmatch(text); match != nil {
			rows = append(rows, concRecord{fields: make(map[string]string), index: match[1], flags: match[2]})
			text = text[len(match[0]):]
		}
		if len(rows) != 0 {
			appendConcProperties(rows[len(rows)-1].fields, text, allowed)
		}
	}
	return rows
}

func appendConcProperties(out map[string]string, text string, allowed map[string]bool) {
	if comment, ok := strings.CutPrefix(strings.TrimSpace(text), ";;;"); ok {
		if allowed["comment"] {
			out["comment"] = strings.TrimSpace(comment)
		}
		return
	}
	for _, pair := range concAssignment.FindAllStringSubmatch(text, -1) {
		if pair[1] == "secret" && allowed["radius-auth-configured"] {
			out["radius-auth-configured"] = "no"
			if pair[2] != "" && pair[2] != `""` {
				out["radius-auth-configured"] = "yes"
			}
			continue
		}
		if pair[1] == "radius-auth-configured" || !allowed[pair[1]] {
			continue
		}
		value := pair[2]
		if strings.HasPrefix(value, "\"") {
			if decoded, err := strconv.Unquote(value); err == nil {
				value = decoded
			}
		}
		out[pair[1]] = value
	}
}

func concRow(kind string, fields map[string]string) equipment.PPReadRow {
	return equipment.PPReadRow{Kind: kind, Conc: &equipment.ConcentratorData{Fields: fields}}
}

func IsConcentratorRecordStart(line string) bool {
	return concIndex.MatchString(line)
}
