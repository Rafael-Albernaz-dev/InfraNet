package atlasclient

import (
	"infradesktop/internal/modules/atlassync"
	"sync"
	"time"
)

const MaxRecentCalls = 20

type changeTick struct {
	at    time.Time
	count int
}

type companyHistory struct {
	calls   []atlassync.RecentCall
	changes []changeTick
}

type CallHistory struct {
	mu          sync.Mutex
	byCompany   map[string]*companyHistory
	maxPerEntry int
}

func NewCallHistory() *CallHistory {
	return &CallHistory{
		byCompany:   make(map[string]*companyHistory),
		maxPerEntry: MaxRecentCalls,
	}
}

func (h *CallHistory) Record(company string, call atlassync.RecentCall, acceptedChanges int, at time.Time) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := h.byCompany[company]
	if entry == nil {
		entry = &companyHistory{}
		h.byCompany[company] = entry
	}
	entry.calls = append(entry.calls, call)
	if len(entry.calls) > h.maxPerEntry {
		entry.calls = entry.calls[len(entry.calls)-h.maxPerEntry:]
	}
	if acceptedChanges > 0 {
		entry.changes = append(entry.changes, changeTick{at: at, count: acceptedChanges})
	}
	entry.pruneChanges(at)
}

func (h *CallHistory) Recent(company string) []atlassync.RecentCall {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := h.byCompany[company]
	if entry == nil || len(entry.calls) == 0 {
		return nil
	}
	out := make([]atlassync.RecentCall, len(entry.calls))
	for i := range entry.calls {
		out[i] = entry.calls[len(entry.calls)-1-i]
	}
	return out
}

func (h *CallHistory) RecentSessionChanges1m(company string, now time.Time) int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry := h.byCompany[company]
	if entry == nil {
		return 0
	}
	entry.pruneChanges(now)
	total := 0
	for _, tick := range entry.changes {
		total += tick.count
	}
	return total
}

func (h *CallHistory) Clear(company string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.byCompany, company)
}

func (c *companyHistory) pruneChanges(now time.Time) {
	cutoff := now.Add(-time.Minute)
	keep := c.changes[:0]
	for _, tick := range c.changes {
		if !tick.at.Before(cutoff) {
			keep = append(keep, tick)
		}
	}
	c.changes = keep
}

func summarizeSyncCall(
	payload atlassync.SyncPayload, at time.Time, statusCode int, errCode string, durationMS int64,
) atlassync.RecentCall {
	call := atlassync.RecentCall{
		At:         at.UTC().Format(time.RFC3339),
		Kind:       "PULSE",
		StatusCode: statusCode,
		ErrorCode:  errCode,
		DurationMS: durationMS,
	}
	kinds := 0
	if payload.SessionsSnapshot != nil {
		call.Kind = "SESSIONS_SNAPSHOT"
		call.Part = payload.SessionsSnapshot.Part
		call.Parts = payload.SessionsSnapshot.Parts
		call.Sessions = len(payload.SessionsSnapshot.Items)
		kinds++
	}
	if payload.InventorySnapshot != nil {
		call.Kind = "INVENTORY"
		call.Equipment = len(payload.InventorySnapshot.Equipment)
		call.Groups = len(payload.InventorySnapshot.Groups)
		call.Links = len(payload.InventorySnapshot.Links)
		kinds++
	}
	if len(payload.SessionChanges) > 0 {
		call.Kind = "SESSION_CHANGES"
		call.Changes = len(payload.SessionChanges)
		if len(payload.SessionChanges) == 1 {
			call.ChangeLogin = payload.SessionChanges[0].Login
			call.ChangeKind = string(payload.SessionChanges[0].Change)
		}
		kinds++
	}
	if len(payload.Events) > 0 {
		call.Kind = "EVENTS"
		call.Events = len(payload.Events)
		kinds++
	}
	if len(payload.LiveReadResults) > 0 {
		call.Kind = "LIVE_READ"
		call.LiveReads = len(payload.LiveReadResults)
		kinds++
	}
	if kinds > 1 {
		call.Kind = "MIXED"
	}
	return call
}
