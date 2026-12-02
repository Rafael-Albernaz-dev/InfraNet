package inventory

import (
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"time"
)

// PulseReader supplies ephemeral reachability without granting collection authority.
type PulseReader interface {
	Snapshot(string, time.Time) (pulse.Snapshot, bool)
}

func pulseTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
func (s *Service) withPulse(devices []Device, profile string, v *View) []Device {
	out := append([]Device(nil), devices...)
	snapshot := s.readPulseMetadata(profile, v)
	for i := range out {
		d := &out[i]
		if d.CPELogin != nil {
			d.Pulse = loginSessionPulse(*d, s.Now())
			continue
		}
		if s.Pulse == nil && d.Pulse == nil {
			continue
		}
		last := ""
		if d.Pulse != nil {
			last = d.Pulse.LastReply
		}
		d.Pulse = &equipment.PulseStatus{LastReply: last}
		status, ok := snapshot.Devices[d.ID]
		if !CollectionActive(*d) || !ok || status.Address != d.Address {
			continue
		}
		reply := pulseTime(status.LastReply)
		if reply == "" {
			reply = last
		}
		d.Pulse = &equipment.PulseStatus{
			State: string(status.State), Since: pulseTime(status.Since),
			LastReply: reply, CheckedAt: pulseTime(status.CheckedAt),
		}
		if status.LatencyLoss.Known {
			loss := status.LatencyLoss.LossPercent
			d.Pulse.LossPercent = &loss
			if loss < 100 && status.LatencyLoss.Latency > 0 {
				ms := float64(status.LatencyLoss.Latency) / float64(time.Millisecond)
				d.Pulse.LatencyMS = &ms
			}
		}
	}
	return out
}

func (s *Service) readPulseMetadata(profile string, v *View) pulse.Snapshot {
	if s.Pulse == nil {
		return pulse.Snapshot{}
	}
	snap, ok := s.Pulse.Snapshot(profile, s.Now())
	if !ok {
		return pulse.Snapshot{}
	}
	v.PulseNetwork = string(snap.Network)
	v.PulseNetworkSince = pulseTime(snap.NetworkSince)
	v.PulseReason = snap.Reason
	v.PulseReasonInterface = snap.ReasonInterface
	v.PulseOnline = countPulseOnline(snap.Devices)
	return snap
}

const cpeSessionFreshWindow = 2 * time.Minute

func loginSessionPulse(d Device, now time.Time) *equipment.PulseStatus {
	result := &equipment.PulseStatus{}
	session := d.CPELogin.Session
	if session == nil {
		return result
	}
	result.LastReply = session.LastOnline
	if result.LastReply == "" && session.State == string(pulse.Online) {
		result.LastReply = session.ReadAt
	}
	at, err := time.Parse(time.RFC3339Nano, session.ReadAt)
	if !CollectionActive(d) || err != nil || now.Before(at) || now.After(at.Add(cpeSessionFreshWindow)) {
		return result
	}
	if session.State != string(pulse.Online) && session.State != string(pulse.Offline) {
		return result
	}
	result.State, result.Since, result.CheckedAt = session.State, session.Since, session.ReadAt
	if session.State == string(pulse.Online) {
		result.LastReply = session.ReadAt
	}
	return result
}
func pulseMatches(d Device, state string) bool {
	if state == "" {
		return true
	}
	current := ""
	if d.Pulse != nil && CollectionActive(d) {
		current = inventoryDeviceState(d)
	}
	if state == "unknown" {
		return current == ""
	}
	return current == state
}

func countPulseOnline(devices map[string]pulse.DeviceStatus) int {
	online := 0
	for _, status := range devices {
		if status.State == pulse.Online {
			online++
		}
	}
	return online
}

func validPulseFilter(state string) bool {
	switch state {
	case "", string(pulse.Online), string(pulse.Offline), equipment.DeviceStateNoAccess, "unknown":
		return true
	default:
		return false
	}
}
