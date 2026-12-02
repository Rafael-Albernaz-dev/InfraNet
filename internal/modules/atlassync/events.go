package atlassync

import (
	"infradesktop/internal/modules/equipment"
	"sort"
	"strings"
	"time"
)

func buildEvents(rows []equipment.EventRow, now time.Time, hash Hasher, san *Sanitizer) []EventItem {
	cutoff := now.UTC().Add(-EventRetention)
	seen := make(map[string]bool, len(rows))
	out := make([]EventItem, 0, len(rows))
	for _, row := range rows {
		item, ok := convertEventRow(row, cutoff, hash, san)
		if !ok || seen[item.EventID] {
			continue
		}
		seen[item.EventID] = true
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt != out[j].StartedAt {
			return out[i].StartedAt < out[j].StartedAt
		}
		return out[i].EventID < out[j].EventID
	})
	return out
}

func convertEventRow(row equipment.EventRow, cutoff time.Time, hash Hasher, san *Sanitizer) (EventItem, bool) {
	kind := strings.ToUpper(strings.TrimSpace(row.Kind))
	if !IsAllowedEventKind(kind) {
		return EventItem{}, false
	}
	started, ok := parseTimestamp(row.Started)
	if !ok {
		return EventItem{}, false
	}
	endedPtr, endedTime := parseOptionalTimestamp(row.Ended)
	effective := started
	if !endedTime.IsZero() {
		effective = endedTime
	}
	if effective.Before(cutoff) {
		return EventItem{}, false
	}
	startedStr := formatUTC(started)
	subject := san.Sanitize(row.Subject)
	idInput := row.DeviceID + "|" + kind + "|" + subject + "|" + startedStr
	return EventItem{
		EventID:   hash(idInput),
		DeviceID:  row.DeviceID,
		Kind:      EventKind(kind),
		Subject:   subject,
		StartedAt: startedStr,
		EndedAt:   endedPtr,
		Reason:    san.Sanitize(row.Reason),
		Before:    san.Sanitize(row.Before),
		After:     san.Sanitize(row.After),
	}, true
}

func parseOptionalTimestamp(raw string) (*string, time.Time) {
	ts, ok := parseTimestamp(raw)
	if !ok {
		return nil, time.Time{}
	}
	formatted := formatUTC(ts)
	return &formatted, ts
}
