package ipc

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"slices"
	"sort"
	"strings"
	"time"
)

func (s *Server) handleInspectEvents(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.equipment == nil || q.Inspect == nil {
		return r
	}
	scope := inspectScopeFromRequest(q, owner)
	if c := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code { return access.OK }); c != access.OK {
		return inspectError(q, foundation.Code(c))
	}
	var dev equipment.Device
	if q.Inspect.DeviceID != "" {
		found, code := s.findInspectDevice(ctx, uid, scope, q.Inspect.DeviceID)
		if code != equipment.OK {
			return inspectError(q, foundation.Code(code))
		}
		dev = found
	}
	since := inspectEventWindow(q.Inspect.SinceSeconds)
	cutoff := time.Now().UTC().Add(-since)
	var events []InspectEvent
	if s.events != nil {
		var listCode equipment.Code
		events, listCode = s.collectUnifiedInspectEvents(ctx, q.Profile, dev.ID, cutoff)
		if listCode != equipment.OK {
			r.Code = foundation.Code(listCode)
			return r
		}
	} else {
		events = s.collectDeviceEvents(ctx, uid, scope, dev)
	}
	if q.Inspect.Network {
		history, code := s.inspectNetworkTimeline(ctx, q.Profile, cutoff)
		if code != equipment.OK {
			return inspectError(q, foundation.Code(code))
		}
		events = append(slices.DeleteFunc(events, isInspectNetworkInterval), history...)
		// The merged timeline orders transitions by when they occurred.
		events = filterInspectTimeline(events, cutoff, q.Inspect.Kind)
	} else {
		events = filterAndSortInspectEvents(events, cutoff, q.Inspect.Kind)
	}
	return s.inspectResponse(q, &InspectView{Events: events})
}

func inspectEventWindow(seconds int64) time.Duration {
	if seconds <= 0 {
		return 24 * time.Hour
	}
	const maxSeconds = int64((365 * 24 * time.Hour) / time.Second)
	return time.Duration(min(seconds, maxSeconds)) * time.Second
}

func filterInspectTimeline(events []InspectEvent, cutoff time.Time, kind string) []InspectEvent {
	filtered := filterAndSortInspectEvents(events, cutoff, kind)
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].At > filtered[j].At })
	return filtered
}

func (s *Server) findInspectDevice(
	ctx context.Context, uid uint32, scope access.Command, deviceID string,
) (equipment.Device, equipment.Code) {
	cursor := 0
	for {
		v, c := s.equipment.Handle(ctx, equipment.Command{
			Op: "inventory.list", UID: uid, Scope: scope, All: true, Cursor: cursor,
		})
		if c != equipment.OK {
			return equipment.Device{}, c
		}
		for _, d := range v.Devices {
			if d.ID == deviceID {
				return d, equipment.OK
			}
		}
		if v.Next == 0 {
			break
		}
		cursor = v.Next
	}
	return equipment.Device{}, equipment.Invalid
}

func (s *Server) collectDeviceEvents(
	ctx context.Context, uid uint32, scope access.Command, d equipment.Device,
) []InspectEvent {
	var out []InspectEvent
	out = append(out, collectPresenceEvents(d)...)
	out = append(out, s.collectRebootEvents(ctx, uid, scope, d)...)
	out = append(out, s.collectSessionDropEvents(ctx, uid, scope, d.ID)...)
	out = append(out, s.collectGapEvents(ctx, uid, scope, d.ID)...)
	return out
}

func collectPresenceEvents(d equipment.Device) []InspectEvent {
	if d.Pulse == nil || d.Pulse.State == "" {
		return nil
	}
	at := d.Pulse.Since
	if at == "" {
		at = d.Pulse.CheckedAt
	}
	if at == "" {
		at = d.Pulse.LastReply
	}
	var out []InspectEvent
	if at != "" {
		out = append(out, InspectEvent{
			Kind: d.Pulse.State, DeviceID: d.ID, At: at,
		})
	}
	if d.Pulse.State == "OFFLINE" && d.Pulse.LastReply != "" && d.Pulse.LastReply != at {
		out = append(out, InspectEvent{
			Kind: "ONLINE", DeviceID: d.ID, At: d.Pulse.LastReply, EndedAt: at,
		})
	}
	return out
}

func (s *Server) collectRebootEvents(
	ctx context.Context, uid uint32, scope access.Command, d equipment.Device,
) []InspectEvent {
	last := d.LastReboot
	var count uint64
	v, c := s.equipment.HandlePP(ctx, equipment.Command{
		Op: "pppoe.monitor-current", UID: uid, Scope: scope,
	}, equipment.PPInput{DeviceID: d.ID, Scope: "equipment"})
	if c == equipment.OK && v.Read != nil {
		for _, r := range v.Read.Rows {
			if r.Kind == "restarts" {
				if r.SourceAt != "" {
					last = r.SourceAt
				}
				if r.Used != nil {
					count = *r.Used
				}
			}
		}
	}
	if last == "" {
		return nil
	}
	if count == 0 {
		count = 1
	}
	return []InspectEvent{{Kind: "reboot", DeviceID: d.ID, At: last, Count: count}}
}

func (s *Server) collectSessionDropEvents(
	ctx context.Context, uid uint32, scope access.Command, deviceID string,
) []InspectEvent {
	var out []InspectEvent
	seen := map[string]bool{}
	v, c := s.equipment.HandlePP(ctx, equipment.Command{
		Op: "pppoe.monitor-current", UID: uid, Scope: scope,
	}, equipment.PPInput{DeviceID: deviceID, Scope: "flapping"})
	if c == equipment.OK && v.Read != nil {
		for _, r := range v.Read.Rows {
			if r.Kind != "flapping" {
				continue
			}
			at := r.Value
			if at == "" {
				at = r.At
			}
			var n uint64 = 1
			if r.Used != nil && *r.Used > 0 {
				n = *r.Used
			}
			seen[r.Login] = true
			out = append(out, InspectEvent{
				Kind: "session_drop", DeviceID: deviceID, At: at, Login: r.Login, Count: n,
			})
		}
	}
	return append(out, s.collectOfflineSessionDrops(ctx, uid, scope, deviceID, seen)...)
}

func (s *Server) collectOfflineSessionDrops(
	ctx context.Context, uid uint32, scope access.Command, deviceID string, seen map[string]bool,
) []InspectEvent {
	v, c := s.equipment.HandlePP(ctx, equipment.Command{
		Op: "pppoe.ppp-list", UID: uid, Scope: scope,
	}, equipment.PPInput{
		DeviceID: deviceID,
		PPPQuery: &equipment.PPPQuery{
			Screen: "sessions", PageSize: 200, Filters: map[string]string{"state": "OFFLINE"},
		},
	})
	if c != equipment.OK {
		return nil
	}
	var out []InspectEvent
	for _, e := range v.Entries {
		if seen[e.Name] || e.Session == nil || e.Session.AbsentStart == "" {
			continue
		}
		seen[e.Name] = true
		out = append(out, InspectEvent{
			Kind: "session_drop", DeviceID: deviceID, At: e.Session.AbsentStart,
			EndedAt: e.Session.AbsentEnd, Login: e.Name, Reason: e.LastReason, Count: 1,
		})
	}
	return out
}

func (s *Server) collectGapEvents(
	ctx context.Context, uid uint32, scope access.Command, deviceID string,
) []InspectEvent {
	var out []InspectEvent
	seen := map[string]bool{}
	v, c := s.equipment.HandlePP(ctx, equipment.Command{
		Op: "pppoe.session-history", UID: uid, Scope: scope,
	}, equipment.PPInput{DeviceID: deviceID, Login: "_"})
	if c == equipment.OK {
		for _, h := range v.History {
			if h.Kind != "gap" {
				continue
			}
			seen[h.Connected] = true
			out = append(out, InspectEvent{
				Kind: "gap", DeviceID: deviceID, At: h.Connected,
				EndedAt: h.Disconnected, Reason: h.Reason,
			})
		}
	}
	mv, mc := s.equipment.HandlePP(ctx, equipment.Command{
		Op: "pppoe.monitor-current", UID: uid, Scope: scope,
	}, equipment.PPInput{DeviceID: deviceID, Scope: "series"})
	if mc == equipment.OK && mv.Read != nil {
		for _, r := range mv.Read.Rows {
			if r.Point != nil && r.Point.Gap && !seen[r.Point.At] {
				seen[r.Point.At] = true
				out = append(out, InspectEvent{
					Kind: "gap", DeviceID: deviceID, At: r.Point.At, Reason: "Lacuna de coleta",
				})
			}
		}
	}
	return out
}

func (s *Server) collectUnifiedInspectEvents(
	ctx context.Context, company, deviceID string, cutoff time.Time,
) ([]InspectEvent, equipment.Code) {
	// ignored: total count is not rendered by inspect events output.
	rows, _, code := s.events.ListEvents(ctx, company, equipment.EventQuery{
		From:     equipment.PPTime(cutoff),
		DeviceID: deviceID,
		Limit:    equipment.EventMaxLimit,
	})
	if code != equipment.OK {
		return nil, code
	}
	out := make([]InspectEvent, 0, len(rows))
	for _, row := range rows {
		ev := InspectEvent{
			Kind:     row.Kind,
			State:    row.State,
			DeviceID: row.DeviceID,
			At:       row.Started,
			Reason:   devicelog.Mask(inspectEventReason(row)),
		}
		if row.Count > 0 {
			ev.Count = uint64(row.Count)
		}
		if inspectEventSubjectIsLogin(row.Kind) {
			ev.Login = row.Subject
		} else if row.Subject != "" {
			subject := devicelog.Mask(row.Subject)
			if ev.Reason == "" {
				ev.Reason = subject
			} else {
				ev.Reason = subject + ": " + ev.Reason
			}
		}
		if row.Ended != "" && row.Ended != row.Started {
			ev.EndedAt = row.Ended
		}
		out = append(out, ev)
	}
	return out, equipment.OK
}

func inspectEventSubjectIsLogin(kind string) bool {
	switch kind {
	case "PPP_SESSION", "AP_CHANGED", "WALLET_REMOVED", "CLIENT_FLAPPING", "PPP_AUTH_REFUSED":
		return true
	default:
		return false
	}
}

func inspectEventReason(row equipment.EventRow) string {
	if row.Reason != "" {
		return row.Reason
	}
	if row.Before != "" && row.After != "" {
		return row.Before + " -> " + row.After
	}
	if row.After != "" {
		return row.After
	}
	return ""
}

func filterAndSortInspectEvents(events []InspectEvent, cutoff time.Time, kindFilter string) []InspectEvent {
	out := []InspectEvent{}
	for _, e := range events {
		if !matchesInspectEventKind(e.Kind, kindFilter) {
			continue
		}
		stamp := e.EndedAt
		if stamp == "" {
			stamp = e.At
		}
		if t, err := time.Parse(time.RFC3339Nano, stamp); err == nil && t.Before(cutoff) {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return inspectEventStamp(out[i]) > inspectEventStamp(out[j]) })
	return out
}

func inspectEventStamp(e InspectEvent) string {
	if e.EndedAt != "" {
		return e.EndedAt
	}
	return e.At
}

func matchesInspectEventKind(kind, filter string) bool {
	f := strings.ToLower(strings.TrimSpace(filter))
	k := strings.ToLower(kind)
	if f == "" {
		return true
	}
	switch f {
	case "presence":
		return k == "online" || k == "offline"
	case "drop", "drops", "queda", "quedas", "session_drop", "session-drop", "ppp_session":
		return k == "session_drop" || k == "ppp_session"
	case "reboot", "reboots", "reinicio", "reinicios", "reinício", "reinícios":
		return k == "reboot"
	case "gap", "gaps", "lacuna", "lacunas":
		return k == "gap" || k == "collection_gap" || k == "log_gap"
	case "port", "ports", "porta", "portas":
		return k == "port_down" || k == "port_up" || k == "port_speed" || k == "port_change" || k == "port_flapping"
	default:
		return k == f
	}
}
