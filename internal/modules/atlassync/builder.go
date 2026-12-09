package atlassync

import (
	"errors"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"strings"
	"time"
)

var (
	errMissingHasher = errors.New("atlassync: hasher is required")
	errBodyTooLarge  = errors.New("atlassync: payload exceeds size limits")
)

type assembledData struct {
	sentAt    string
	sessObsAt string
	invObsAt  string
	sessions  []Session
	equipment []EquipmentItem
	groups    []GroupItem
	links     []LinkItem
	events    []EventItem
}

func BuildPreview(now time.Time, data SourceData, hash Hasher, size BodySizer) (PreviewResult, error) {
	if hash == nil {
		return PreviewResult{}, errMissingHasher
	}
	nowUTC := now.UTC()
	sessions, sessObsAt := buildSessions(data)
	equip, groups, links, invObsAt := buildInventory(data)
	events := buildEvents(data.Events, nowUTC, hash)

	if sessObsAt == "" {
		sessObsAt = formatUTC(nowUTC)
	}
	if invObsAt == "" {
		invObsAt = formatUTC(nowUTC)
	}
	in := assembledData{
		sentAt:    formatUTC(nowUTC),
		sessObsAt: sessObsAt,
		invObsAt:  invObsAt,
		sessions:  sessions,
		equipment: equip,
		groups:    groups,
		links:     links,
		events:    events,
	}
	payloads, openTotal, gzipTotal, err := packPayloads(in, hash, size)
	if err != nil {
		return PreviewResult{}, err
	}
	summary := summarizePreview(in, len(payloads), openTotal, gzipTotal)
	return PreviewResult{Summary: summary, Payloads: payloads}, nil
}

func BuildSessionsSnapshots(now time.Time, data SourceData, hash Hasher) ([]SessionsSnapshot, error) {
	if hash == nil {
		return nil, errMissingHasher
	}
	sessions, obsAt := buildSessions(data)
	if obsAt == "" {
		obsAt = formatUTC(now.UTC())
	}
	return splitSessions(sessions, obsAt, hash, MaxSnapshotItems), nil
}

func BuildInventorySnapshots(now time.Time, data SourceData, hash Hasher) ([]InventorySnapshot, error) {
	if hash == nil {
		return nil, errMissingHasher
	}
	// ignored: Inventory freshness is the time we captured the projection; each device reports its own last reading.
	equip, groups, links, _ := buildInventory(data)
	obsAt := now.UTC().Format(time.RFC3339Nano)
	in := assembledData{invObsAt: obsAt, equipment: equip, groups: groups, links: links}
	return splitInventory(in, hash, MaxSnapshotItems), nil
}

func BuildEvents(now time.Time, rows []equipment.EventRow, hash Hasher) ([]EventItem, error) {
	if hash == nil {
		return nil, errMissingHasher
	}
	return buildEvents(rows, now.UTC(), hash), nil
}

func packPayloads(in assembledData, hash Hasher, size BodySizer) ([]SyncPayload, int, int, error) {
	sessParts := splitSessions(in.sessions, in.sessObsAt, hash, MaxSnapshotItems)
	invParts := splitInventory(in, hash, MaxSnapshotItems)
	payloads := assemblePayloads(in.sentAt, sessParts, invParts, in.events)
	if size == nil {
		return payloads, 0, 0, nil
	}
	return fitPayloadsToLimits(in, hash, size, payloads)
}

func assemblePayloads(
	sentAt string, sessParts []SessionsSnapshot, invParts []InventorySnapshot, events []EventItem,
) []SyncPayload {
	if len(sessParts) == 1 && len(invParts) == 1 {
		p := SyncPayload{
			ContractVersion:   ContractVersion,
			Sequence:          1,
			SentAt:            sentAt,
			SessionsSnapshot:  &sessParts[0],
			InventorySnapshot: &invParts[0],
		}
		if len(events) > 0 {
			p.Events = events
		}
		return []SyncPayload{p}
	}
	return assembleSeparatePayloads(sentAt, sessParts, invParts, events)
}

func fitPayloadsToLimits(
	in assembledData, hash Hasher, size BodySizer, initial []SyncPayload,
) ([]SyncPayload, int, int, error) {
	if openTotal, gzipTotal, ok, err := measurePayloads(initial, size); err != nil {
		return nil, 0, 0, err
	} else if ok {
		return initial, openTotal, gzipTotal, nil
	}
	for limit := MaxSnapshotItems / 2; limit >= 1; limit /= 2 {
		sessParts := splitSessions(in.sessions, in.sessObsAt, hash, limit)
		invParts := splitInventory(in, hash, limit)
		candidate := assembleSeparatePayloads(in.sentAt, sessParts, invParts, in.events)
		openTotal, gzipTotal, ok, err := measurePayloads(candidate, size)
		if err != nil {
			return nil, 0, 0, err
		}
		if ok {
			return candidate, openTotal, gzipTotal, nil
		}
	}
	return nil, 0, 0, errBodyTooLarge
}

func assembleSeparatePayloads(
	sentAt string, sessParts []SessionsSnapshot, invParts []InventorySnapshot, events []EventItem,
) []SyncPayload {
	out := make([]SyncPayload, 0, len(sessParts)+len(invParts)+1)
	var seq uint64
	for i := range sessParts {
		seq++
		part := sessParts[i]
		out = append(out, SyncPayload{ContractVersion: ContractVersion, Sequence: seq, SentAt: sentAt, SessionsSnapshot: &part})
	}
	for i := range invParts {
		seq++
		part := invParts[i]
		out = append(out, SyncPayload{ContractVersion: ContractVersion, Sequence: seq, SentAt: sentAt, InventorySnapshot: &part})
	}
	if len(events) > 0 {
		seq++
		out = append(out, SyncPayload{ContractVersion: ContractVersion, Sequence: seq, SentAt: sentAt, Events: events})
	}
	return out
}

func measurePayloads(payloads []SyncPayload, size BodySizer) (int, int, bool, error) {
	openTotal, gzipTotal := 0, 0
	for _, p := range payloads {
		openBytes, gzipBytes, err := size(p)
		if err != nil {
			return 0, 0, false, err
		}
		if openBytes > MaxBodyOpenBytes || gzipBytes > MaxBodyGzipBytes {
			return 0, 0, false, nil
		}
		openTotal += openBytes
		gzipTotal += gzipBytes
	}
	return openTotal, gzipTotal, true, nil
}

func splitSessions(items []Session, observedAt string, hash Hasher, maxPerPart int) []SessionsSnapshot {
	snapID := shortHashID("snap_sess_", hash, fmt.Sprintf("%s|%d", observedAt, len(items)))
	if len(items) == 0 {
		return []SessionsSnapshot{{
			SnapshotID: snapID, ObservedAt: observedAt, Part: 1, Parts: 1, Items: []Session{},
		}}
	}
	totalParts := (len(items) + maxPerPart - 1) / maxPerPart
	out := make([]SessionsSnapshot, 0, totalParts)
	for i := 0; i < totalParts; i++ {
		start := i * maxPerPart
		end := min(len(items), start+maxPerPart)
		out = append(out, SessionsSnapshot{
			SnapshotID: snapID, ObservedAt: observedAt, Part: i + 1, Parts: totalParts, Items: items[start:end],
		})
	}
	return out
}

func splitInventory(in assembledData, hash Hasher, maxPerPart int) []InventorySnapshot {
	equip, groups, links := in.equipment, in.groups, in.links
	seed := fmt.Sprintf("%s|%d|%d|%d", in.invObsAt, len(equip), len(groups), len(links))
	snapID := shortHashID("snap_inv_", hash, seed)
	if len(equip)+len(groups)+len(links) <= maxPerPart {
		return []InventorySnapshot{{
			SnapshotID: snapID, ObservedAt: in.invObsAt, Part: 1, Parts: 1,
			Equipment: nonNilEquipment(equip), Groups: nonNilGroups(groups), Links: nonNilLinks(links),
		}}
	}
	var out []InventorySnapshot
	eIdx, gIdx, lIdx := 0, 0, 0
	for eIdx < len(equip) || gIdx < len(groups) || lIdx < len(links) {
		rem := maxPerPart
		eEnd := min(len(equip), eIdx+rem)
		rem -= eEnd - eIdx
		gEnd := min(len(groups), gIdx+rem)
		rem -= gEnd - gIdx
		lEnd := min(len(links), lIdx+rem)
		out = append(out, InventorySnapshot{
			SnapshotID: snapID, ObservedAt: in.invObsAt, Part: len(out) + 1,
			Equipment: nonNilEquipment(equip[eIdx:eEnd]),
			Groups:    nonNilGroups(groups[gIdx:gEnd]),
			Links:     nonNilLinks(links[lIdx:lEnd]),
		})
		eIdx, gIdx, lIdx = eEnd, gEnd, lEnd
	}
	for i := range out {
		out[i].Parts = len(out)
	}
	return out
}

func summarizePreview(in assembledData, parts, openBytes, gzipBytes int) PreviewSummary {
	s := PreviewSummary{
		Sessions:  len(in.sessions),
		Equipment: len(in.equipment),
		Groups:    len(in.groups),
		Links:     len(in.links),
		Events:    len(in.events),
		Parts:     parts,
		OpenBytes: openBytes,
		GzipBytes: gzipBytes,
	}
	for _, sess := range in.sessions {
		switch sess.State {
		case SessionOnline:
			s.SessionsOnline++
		case SessionOffline:
			s.SessionsOffline++
		case SessionBlocked:
			s.SessionsBlocked++
		}
		if sess.CPEMAC == nil {
			s.SessionsWithoutCPEMAC++
		}
		if sess.Signal.DBM == nil {
			s.SessionsWithoutSignal++
		}
	}
	for _, eq := range in.equipment {
		if eq.Kind == KindUnknown {
			s.EquipmentUnknownKind++
		}
		if eq.Vendor == nil {
			s.EquipmentNullVendor++
		}
		if eq.Model == nil {
			s.EquipmentNullModel++
		}
		if eq.Firmware == nil {
			s.EquipmentNullFirmware++
		}
	}
	return s
}

func shortHashID(prefix string, hash Hasher, input string) string {
	h := hash(input)
	if len(h) > 16 {
		h = h[:16]
	}
	return prefix + h
}

func parseTimestamp(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	if ts, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		return ts.UTC(), true
	}
	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return ts.UTC(), true
	}
	return time.Time{}, false
}

func normalizeTimestampPtr(raw string) *string {
	ts, ok := parseTimestamp(raw)
	if !ok {
		return nil
	}
	formatted := formatUTC(ts)
	return &formatted
}

func formatUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func formatTimeOrEmpty(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return formatUTC(t)
}

func nonNilEquipment(in []EquipmentItem) []EquipmentItem {
	if in == nil {
		return []EquipmentItem{}
	}
	return in
}

func nonNilGroups(in []GroupItem) []GroupItem {
	if in == nil {
		return []GroupItem{}
	}
	return in
}

func nonNilLinks(in []LinkItem) []LinkItem {
	if in == nil {
		return []LinkItem{}
	}
	return in
}
