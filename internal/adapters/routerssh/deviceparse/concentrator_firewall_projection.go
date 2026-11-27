package deviceparse

import (
	"strconv"
	"strings"
)

type firewallRecord struct {
	id     string
	fields map[string]string
}

func firewallRecords(raw, prefix, marker, keys string) ([]firewallRecord, string, bool) {
	fields := strings.Fields(keys)
	var rows []firewallRecord
	seen := make(map[string]bool)
	for {
		line, rest, ok := firewallLine(raw)
		if !ok {
			return nil, "", false
		}
		if line == marker {
			return rows, rest, true
		}
		id, ok := strings.CutPrefix(line, prefix)
		if !ok || !validFirewallID(id) || seen[id] {
			return nil, "", false
		}
		seen[id] = true
		record, rest, ok := readFirewallRecord(id, rest, fields)
		if !ok {
			return nil, "", false
		}
		rows, raw = append(rows, record), rest
	}
}

func validFirewallID(id string) bool {
	if len(id) < 2 || len(id) > 17 || id[0] != '*' {
		return false
	}
	// ignored: only the stable RouterOS ID grammar matters.
	_, err := strconv.ParseUint(id[1:], 16, 64)
	return err == nil
}

func firewallLine(raw string) (string, string, bool) {
	line, rest, ok := strings.Cut(strings.TrimLeft(raw, "\r\n"), "\n")
	return strings.TrimSuffix(line, "\r"), rest, ok
}

func readFirewallRecord(id, raw string, keys []string) (firewallRecord, string, bool) {
	record := firewallRecord{id: id, fields: make(map[string]string, len(keys))}
	for _, key := range keys {
		value, rest, ok := readFirewallField(raw, key)
		if !ok {
			return firewallRecord{}, "", false
		}
		if value != "" {
			record.fields[key] = value
		}
		raw = rest
	}
	return record, raw, true
}

func readFirewallField(raw, key string) (string, string, bool) {
	raw, hasKey := strings.CutPrefix(raw, key+"\t")
	size, value, hasSize := strings.Cut(raw, "\t")
	n, err := strconv.Atoi(size)
	if !hasKey || !hasSize || err != nil || n < 0 || n > len(value) {
		return "", "", false
	}
	end, hasTerminator := strings.CutPrefix(value[n:], "|")
	if !hasTerminator {
		return "", "", false
	}
	end = strings.TrimPrefix(end, "\r")
	rest, ok := strings.CutPrefix(end, "\n")
	return value[:n], rest, ok
}
