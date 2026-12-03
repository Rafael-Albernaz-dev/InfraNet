package atlasclient

import (
	"context"
	"encoding/json"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"time"
)

func (w *Worker) refreshOutbox(ctx context.Context, rec *atlassync.LinkRecord, now time.Time) {
	if w.lastEventWatermark.IsZero() && rec.LastEventsAt != "" {
		if ts, err := time.Parse(time.RFC3339, rec.LastEventsAt); err == nil {
			w.lastEventWatermark = ts.UTC()
			w.seenAtWatermark = decodeEventIDSet(rec.LastEventIDs)
		}
	}
	since := w.lastEventWatermark
	if since.IsZero() {
		since = now.Add(-atlassync.EventRetention)
	}
	sessDue := w.sessionsDue(rec, now)
	modSeq := w.cfg.Store.EquipmentModSeq(w.cfg.Company)
	invDue := w.inventoryDue(rec, now, modSeq)
	if !sessDue && !invDue {
		if rows, code := w.cfg.Store.ReadAtlasEvents(ctx, w.cfg.Company, since); code == equipment.OK {
			w.refreshEvents(ctx, rec, rows, now)
		}
		return
	}
	src, code := w.cfg.Store.ReadAtlasSource(ctx, w.cfg.Company, since)
	if code != equipment.OK {
		return
	}
	w.applyPulse(src, now)
	if sessDue {
		w.refreshSessions(ctx, rec, src, now)
	}
	if invDue {
		w.refreshInventory(ctx, rec, src, now)
		w.lastEquipModSeq = modSeq
		w.hasEquipModSeq = true
	}
	w.refreshEvents(ctx, rec, src.Events, now)
}

func (w *Worker) sessionsDue(rec *atlassync.LinkRecord, now time.Time) bool {
	if rec.LastSessionsAt == "" {
		return true
	}
	ts, err := time.Parse(time.RFC3339, rec.LastSessionsAt)
	return err != nil || now.Sub(ts) >= w.cfg.SessionsInterval
}

func (w *Worker) inventoryDue(rec *atlassync.LinkRecord, now time.Time, modSeq uint64) bool {
	if w.forceFullInventory || rec.LastInventoryAt == "" {
		return true
	}
	if w.hasEquipModSeq && modSeq != w.lastEquipModSeq {
		return true
	}
	ts, err := time.Parse(time.RFC3339, rec.LastInventoryAt)
	return err != nil || now.Sub(ts) >= w.cfg.InventoryInterval
}

func (w *Worker) applyPulse(src atlassync.SourceData, now time.Time) {
	if w.cfg.Pulse == nil {
		return
	}
	snap, ok := w.cfg.Pulse.Snapshot(w.cfg.Company, now)
	if !ok {
		return
	}
	for i := range src.Devices {
		d := &src.Devices[i]
		if status, exists := snap.Devices[d.Device.ID]; exists && status.Address == d.Device.Address {
			d.PresenceState = string(status.State)
		}
	}
}

func (w *Worker) refreshSessions(ctx context.Context, rec *atlassync.LinkRecord, src atlassync.SourceData, now time.Time) {
	if rec.LastSessionsAt != "" {
		if ts, err := time.Parse(time.RFC3339, rec.LastSessionsAt); err == nil && now.Sub(ts) < w.cfg.SessionsInterval {
			return
		}
	}
	parts, err := atlassync.BuildSessionsSnapshots(now, src, SHA256Hex)
	if err != nil || len(parts) == 0 {
		return
	}
	_ = w.cfg.Store.PutAtlasSessionsSnapshot(ctx, w.cfg.Company, parts) // ignored: retried on next tick.
}

func (w *Worker) refreshInventory(ctx context.Context, rec *atlassync.LinkRecord, src atlassync.SourceData, now time.Time) {
	parts, err := atlassync.BuildInventorySnapshots(now, src, SHA256Hex)
	if err != nil || len(parts) == 0 {
		return
	}
	invHash := inventoryContentHash(parts)
	due := w.forceFullInventory || rec.LastInventoryAt == "" || rec.LastInventoryHash != invHash
	if !due {
		if ts, err := time.Parse(time.RFC3339, rec.LastInventoryAt); err != nil || now.Sub(ts) >= w.cfg.InventoryInterval {
			due = true
		}
	}
	if !due {
		return
	}
	if w.cfg.Store.PutAtlasInventorySnapshot(ctx, w.cfg.Company, parts) == equipment.OK {
		w.forceFullInventory = false
	}
}

func (w *Worker) refreshEvents(ctx context.Context, rec *atlassync.LinkRecord, rows []equipment.EventRow, now time.Time) {
	events, err := atlassync.BuildEvents(now, rows, SHA256Hex)
	if err != nil || len(events) == 0 {
		return
	}
	filtered := make([]atlassync.EventItem, 0, len(events))
	maxTS := w.lastEventWatermark
	nextSeen := copyEventIDSet(w.seenAtWatermark)
	for _, ev := range events {
		ts, err := time.Parse(time.RFC3339, ev.StartedAt)
		if err == nil && !w.lastEventWatermark.IsZero() {
			if ts.Before(w.lastEventWatermark) {
				continue
			}
			if ts.Equal(w.lastEventWatermark) && w.seenAtWatermark[ev.EventID] {
				continue
			}
		}
		filtered = append(filtered, ev)
		if err == nil {
			if ts.After(maxTS) {
				maxTS = ts
				nextSeen = map[string]bool{ev.EventID: true}
			} else if ts.Equal(maxTS) {
				nextSeen[ev.EventID] = true
			}
		}
	}
	if len(filtered) > 0 && w.cfg.Store.AddAtlasEvents(ctx, w.cfg.Company, filtered) == equipment.OK {
		w.lastEventWatermark = maxTS
		w.seenAtWatermark = nextSeen
		rec.LastEventsAt = maxTS.UTC().Format(time.RFC3339)
		rec.LastEventIDs = encodeEventIDSet(nextSeen)
		_ = w.cfg.Store.UpdateAtlasEventsWatermark(ctx, w.cfg.Company, rec.LastEventsAt, rec.LastEventIDs) // ignored: retried on next tick.
	}
}

func decodeEventIDSet(raw string) map[string]bool {
	out := make(map[string]bool)
	if raw == "" {
		return out
	}
	var ids []string
	if json.Unmarshal([]byte(raw), &ids) == nil {
		for _, id := range ids {
			out[id] = true
		}
	}
	return out
}

func encodeEventIDSet(set map[string]bool) string {
	if len(set) == 0 {
		return ""
	}
	ids := make([]string, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return ""
	}
	return string(raw)
}

func copyEventIDSet(src map[string]bool) map[string]bool {
	out := make(map[string]bool, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func inventoryContentHash(parts []atlassync.InventorySnapshot) string {
	type canonical struct {
		Equipment []atlassync.EquipmentItem `json:"equipment"`
		Groups    []atlassync.GroupItem     `json:"groups"`
		Links     []atlassync.LinkItem      `json:"links"`
	}
	var c canonical
	for _, p := range parts {
		c.Equipment = append(c.Equipment, p.Equipment...)
		c.Groups = append(c.Groups, p.Groups...)
		c.Links = append(c.Links, p.Links...)
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return SHA256Hex(string(raw))
}

func collectEventIDs(items []atlassync.EventItem) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.EventID
	}
	return ids
}

func collectChangeIDs(items []atlassync.SessionChange) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ChangeID
	}
	return ids
}

func collectLiveReadIDs(items []atlassync.LiveReadResult) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.RequestID
	}
	return ids
}
