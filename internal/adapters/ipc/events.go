package ipc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"strings"
	"time"
)

var eventsFields = map[string][]string{
	"events.list": {"period", "device_id", "kind", "source", "priority", "open_only", "event_id", "offset", "limit", "subject"},
}

type eventPageLister interface {
	ListEventPage(context.Context, string, equipment.EventQuery) ([]equipment.EventRow, int, equipment.EventCounts, equipment.Code)
}

type eventDeviceLister interface {
	ListEventDevices(context.Context, string) ([]equipment.EventDevice, equipment.Code)
}

// ignored: only the presence outcome is needed here.
func isEvents(op string) bool { _, ok := eventsFields[op]; return ok }

func AttachEvents(s *Server, store equipment.EventsStore) { s.events = store }

func validateEvents(b []byte, q Request, fields map[string]json.RawMessage) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	keys := []string{"version", "request_id", "op", "capability", "contract_revision", "session", "profile_id",
		"activation_id", "expected_profile", "expected_activation", "events"}
	if len(fields) != len(keys) || q.Events == nil ||
		!access.ValidCompanyID(q.ExpectedProfile) || !validID(q.ExpectedActivation) {
		return q, foundation.Invalid
	}
	for _, key := range keys {
		// ignored: only field presence is checked here.
		if _, ok := fields[key]; !ok {
			return q, foundation.Invalid
		}
	}
	if !strictPPObject(fields["events"], eventsFields[q.Op]) {
		return q, foundation.Invalid
	}
	var in equipment.EventsInput
	if strict(fields["events"], &in) != nil || !validEventsInput(in) {
		return q, foundation.Invalid
	}
	q.Events = &in
	return q, foundation.OK
}

func validEventsInput(in equipment.EventsInput) bool {
	if !validEventPeriod(in.Period) || !validEventSource(in.Source) {
		return false
	}
	if in.DeviceID != "" && !access.ValidCompanyID(in.DeviceID) {
		return false
	}
	if len(in.Subject) > 256 || !validEventSelection(in) {
		return false
	}
	return in.Offset >= 0 && in.Limit >= 0 && in.Limit <= equipment.EventMaxLimit
}

func validEventSelection(in equipment.EventsInput) bool {
	if in.Kind != "" && !validEventKinds(in.Kind) || len(in.Priority) > 3 || len(in.EventID) > 128 {
		return false
	}
	for _, value := range in.Priority {
		switch value {
		case equipment.EventCritical, equipment.EventMedium, equipment.EventLow:
		default:
			return false
		}
	}
	return true
}

func validEventPeriod(period string) bool {
	switch period {
	case "", equipment.EventPeriod24h, equipment.EventPeriod7d, equipment.EventPeriod30d, equipment.EventPeriod1y:
		return true
	default:
		return false
	}
}

func validEventSource(source string) bool {
	switch source {
	case "", equipment.EventSourceCollector, equipment.EventSourceRouterLog, equipment.EventSourceInferred, equipment.EventSourceTerminal:
		return true
	default:
		return false
	}
}

func validEventKinds(raw string) bool {
	if len(raw) > 128 {
		return false
	}
	for _, part := range strings.Split(raw, ",") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
				return false
			}
		}
	}
	return true
}

func eventsPeriodFrom(now time.Time, period string) time.Time {
	switch period {
	case equipment.EventPeriod7d:
		return now.Add(-7 * 24 * time.Hour)
	case equipment.EventPeriod30d:
		return now.Add(-30 * 24 * time.Hour)
	case equipment.EventPeriod1y:
		return now.Add(-365 * 24 * time.Hour)
	default:
		return now.Add(-24 * time.Hour)
	}
}

func (s *Server) dispatchEvents(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.events == nil || q.Events == nil {
		r.Code = foundation.Unavailable
		return r
	}
	if subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		r.Code = foundation.Unauthenticated
		return r
	}
	s.reapSessionsFor(q)
	scope := capabilityScope(q, owner)
	var view equipment.EventsView
	code := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code {
		return s.loadEventsView(ctx, q.Profile, *q.Events, &view)
	})
	r.Code = foundation.Code(code)
	if code != access.OK {
		return r
	}
	encoded, err := json.Marshal(view)
	if err != nil || len(encoded) > clientFrameLimit(q.Op, true)-4096 {
		r.Code = foundation.Code(equipment.Limit)
		return r
	}
	r.Data = &Data{
		ContractRevision: ProductRevision, ProductVersion: ProductVersion,
		Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
		Authenticated: true, Events: &view,
	}
	return r
}

func (s *Server) loadEventsView(
	ctx context.Context, company string, in equipment.EventsInput, out *equipment.EventsView,
) access.Code {
	now := time.Now().UTC()
	limit := in.Limit
	if limit <= 0 || limit > equipment.EventMaxLimit {
		limit = equipment.EventMaxLimit
	}
	query := equipment.EventQuery{
		From:     equipment.PPTime(eventsPeriodFrom(now, in.Period)),
		DeviceID: in.DeviceID, Kind: in.Kind, Source: in.Source, Subject: in.Subject,
		Priority: in.Priority, OpenOnly: in.OpenOnly, EventID: in.EventID,
		Offset: in.Offset, Limit: limit,
		HideGrouped: in.DeviceID == "" && in.EventID == "" && in.Kind != "PPP_SESSION",
	}
	if query.EventID != "" {
		query.From = ""
	}
	rows, total, counts, code := readEventPage(ctx, s.events, company, query)
	if code != equipment.OK {
		return access.Code(code)
	}
	var devices []equipment.EventDevice
	if lister, ok := s.events.(eventDeviceLister); ok && in.EventID == "" {
		listed, dcode := lister.ListEventDevices(ctx, company)
		if dcode == equipment.OK {
			devices = listed
		}
	}
	*out = equipment.EventsView{
		Rows:    rows,
		Total:   total,
		More:    in.Offset+len(rows) < total,
		At:      equipment.PPTime(now),
		Devices: devices,
		Counts:  counts,
	}
	return access.OK
}

func readEventPage(ctx context.Context, store equipment.EventsStore, company string, q equipment.EventQuery) (
	[]equipment.EventRow, int, *equipment.EventCounts, equipment.Code,
) {
	if lister, ok := store.(eventPageLister); ok {
		rows, total, counts, code := lister.ListEventPage(ctx, company, q)
		return rows, total, &counts, code
	}
	rows, total, code := store.ListEvents(ctx, company, q)
	return rows, total, nil, code
}
