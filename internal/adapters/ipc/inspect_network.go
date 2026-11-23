package ipc

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/pulse"
)

func (s *Server) inspectNetworkTimeline(ctx context.Context, profile string, cutoff time.Time) ([]InspectEvent, equipment.Code) {
	if s.events == nil {
		return nil, equipment.Unavailable
	}
	// ignored: the total is unnecessary for a bounded diagnostic timeline.
	rows, _, code := s.events.ListEvents(ctx, profile, equipment.EventQuery{
		From: equipment.PPTime(cutoff), Kind: pulse.EventNoNetwork + "," + pulse.EventNoEdgeAccess, Limit: equipment.EventMaxLimit,
	})
	if code != equipment.OK {
		return nil, code
	}
	events := make([]InspectEvent, 0, len(rows))
	for _, row := range rows {
		down, up := networkTransitionKinds(row.Reason)
		events = append(events, InspectEvent{Kind: down, At: row.Started, Reason: row.Reason})
		if row.Ended != "" {
			events = append(events, InspectEvent{Kind: up, At: row.Ended, Reason: row.Reason})
		}
	}
	return events, equipment.OK
}

func isInspectNetworkInterval(event InspectEvent) bool {
	return event.Kind == pulse.EventNoNetwork || event.Kind == pulse.EventNoEdgeAccess
}

func networkTransitionKinds(reason string) (string, string) {
	switch reason {
	case pulse.ReasonVPNDown:
		return "VPN_DOWN", "VPN_UP"
	case pulse.ReasonLocalOffline:
		return "ROUTE_DOWN", "ROUTE_UP"
	default:
		return "NETWORK_UNREACHABLE", "NETWORK_REACHABLE"
	}
}

func (c *InspectClient) NetworkEvents(
	ctx context.Context, target string, since time.Duration, kind string,
) ([]InspectEvent, foundation.Code) {
	in := &InspectInput{Network: true, SinceSeconds: int64(since / time.Second), Kind: kind}
	if target != "" {
		resolved, code := c.inspectDiagnosticTarget(ctx, target)
		if code != foundation.OK {
			return nil, code
		}
		in.DeviceID = resolved.DeviceID
	}
	view, code := c.inspectDiagnosticCall(ctx, "inspect.events", in)
	maskInspectEventLogins(view.Events)
	for i := range view.Events {
		if view.Events[i].DeviceID != "" {
			// Equipment event notes can contain arbitrary inventory labels.
			view.Events[i].Reason = ""
		}
	}
	return view.Events, code
}
