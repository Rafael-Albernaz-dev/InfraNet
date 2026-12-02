package atlassync

import (
	"sort"
	"time"
)

type Outbox struct {
	sessions  *SessionsSnapshot
	inventory *InventorySnapshot
	events    map[string]EventItem
	changes   map[string]SessionChange
}

func NewOutbox() *Outbox {
	return &Outbox{
		events:  make(map[string]EventItem),
		changes: make(map[string]SessionChange),
	}
}

func (o *Outbox) PutSessions(snap SessionsSnapshot) {
	cp := snap
	if snap.Items != nil {
		cp.Items = append([]Session(nil), snap.Items...)
	}
	o.sessions = &cp
}

func (o *Outbox) PutInventory(snap InventorySnapshot) {
	cp := snap
	if snap.Equipment != nil {
		cp.Equipment = append([]EquipmentItem(nil), snap.Equipment...)
	}
	if snap.Groups != nil {
		cp.Groups = append([]GroupItem(nil), snap.Groups...)
	}
	if snap.Links != nil {
		cp.Links = append([]LinkItem(nil), snap.Links...)
	}
	o.inventory = &cp
}

func (o *Outbox) AddEvents(items []EventItem) {
	for _, ev := range items {
		if ev.EventID == "" {
			continue
		}
		// ignored: only deduplication by event_id is needed.
		if _, exists := o.events[ev.EventID]; !exists {
			o.events[ev.EventID] = ev
		}
	}
}

func (o *Outbox) AddSessionChanges(items []SessionChange) {
	for _, ch := range items {
		if ch.ChangeID == "" {
			continue
		}
		// ignored: only deduplication by change_id is needed.
		if _, exists := o.changes[ch.ChangeID]; !exists {
			o.changes[ch.ChangeID] = ch
		}
	}
}

func (o *Outbox) Pending(now time.Time) (*SessionsSnapshot, []EventItem) {
	o.prune(now)
	events := make([]EventItem, 0, len(o.events))
	for _, ev := range o.events {
		events = append(events, ev)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].StartedAt != events[j].StartedAt {
			return events[i].StartedAt < events[j].StartedAt
		}
		return events[i].EventID < events[j].EventID
	})
	var sess *SessionsSnapshot
	if o.sessions != nil {
		cp := *o.sessions
		sess = &cp
	}
	return sess, events
}

func (o *Outbox) PendingInventory() *InventorySnapshot {
	if o.inventory == nil {
		return nil
	}
	cp := *o.inventory
	return &cp
}

func (o *Outbox) PendingChanges(now time.Time) []SessionChange {
	o.prune(now)
	out := make([]SessionChange, 0, len(o.changes))
	for _, ch := range o.changes {
		out = append(out, ch)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At < out[j].At
		}
		return out[i].ChangeID < out[j].ChangeID
	})
	return out
}

func (o *Outbox) prune(now time.Time) {
	cutoff := now.UTC().Add(-EventRetention)
	for id, ev := range o.events {
		if ts, ok := parseTimestamp(ev.StartedAt); ok && ts.Before(cutoff) {
			delete(o.events, id)
		}
	}
	for id, ch := range o.changes {
		if ts, ok := parseTimestamp(ch.At); ok && ts.Before(cutoff) {
			delete(o.changes, id)
		}
	}
}
