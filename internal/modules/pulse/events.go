package pulse

import "time"

const (
	EventNoNetwork         = "NO_NETWORK"
	EventNoEdgeAccess      = "NO_EDGE_ACCESS"
	EventBurst             = "BURST"
	EventEdgeNoResponse    = "EDGE_NO_RESPONSE"
	EventGatewayNoResponse = "GATEWAY_NO_RESPONSE"
)

func NetworkEventKind(net Network) string {
	switch net {
	case NoResponse:
		return EventNoNetwork
	case EdgeUnreachable:
		return EventNoEdgeAccess
	default:
		return ""
	}
}

type Identity struct{ Firmware, Name, Model, Serial string }
type IdentityChange struct{ Kind, Before, After string }
type ClientSample struct {
	At      time.Time
	Clients int
}

const (
	clientLossWindow  = 2 * time.Minute
	clientLossMinDrop = 5
)

func ClientsLost(previous []ClientSample, current ClientSample) (int, bool) {
	cutoff := current.At.Add(-clientLossWindow)
	peak := 0
	for _, sample := range previous {
		if sample.At.Before(cutoff) || sample.At.After(current.At) {
			continue
		}
		if sample.Clients > peak {
			peak = sample.Clients
		}
	}
	if peak == 0 {
		return 0, false
	}
	drop := peak - current.Clients
	return peak, drop >= clientLossMinDrop && current.Clients*2 <= peak
}

func IdentityChanges(before, after Identity) []IdentityChange {
	values := []IdentityChange{
		{"firmware", before.Firmware, after.Firmware},
		{"identity", before.Name, after.Name},
		{"model", before.Model, after.Model},
		{"replaced", before.Serial, after.Serial},
	}
	out := []IdentityChange{}
	for _, v := range values {
		if v.Before != "" && v.After != "" && v.Before != v.After {
			out = append(out, v)
		}
	}
	return out
}

func PresenceChanged(previous, current DeviceStatus) bool {
	return current.State != Unknown && (previous.Address != current.Address || previous.State != current.State)
}

func PresenceDue(previous, current DeviceStatus, saved, now time.Time) bool {
	return current.State != Unknown && (PresenceChanged(previous, current) || now.Sub(saved) >= time.Minute)
}

// CollectionGap opens a gap only after more than 2 min without a session list:
// one lost 60 s cycle is not a blind interval.
func CollectionGap(last, failed, now time.Time) time.Time {
	if last.IsZero() || now.Sub(last) <= 2*time.Minute {
		return time.Time{}
	}
	if !failed.IsZero() {
		return failed
	}
	return last
}
