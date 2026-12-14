// Package pulse owns credential-free reachability observations in memory.
package pulse

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

type Target struct {
	Policy           equipment.PulsePolicy
	ID, Address      string
	Edge             bool
	MaintenanceUntil time.Time
}

func (t Target) InMaintenance(now time.Time) bool {
	return !t.MaintenanceUntil.IsZero() && now.Before(t.MaintenanceUntil)
}

type Outcome string

const (
	Reply            Outcome = "reply"
	NoReply          Outcome = "no_reply"
	ProbeUnavailable Outcome = "probe_unavailable"
)

type State string

const (
	Unknown State = ""
	Online  State = "ONLINE"
	Offline State = "OFFLINE"
)

type Network string

const (
	NetworkOK       Network = "ok"
	NoResponse      Network = "no_response"
	EdgeUnreachable Network = "no_edge"
	ProbeBlocked    Network = "probe_blocked"
)

const (
	ReasonNoReply       = "no_reply"
	ReasonLocalOffline  = "local_offline"
	ReasonEdgeSilent    = "edge_silent"
	ReasonVPNDown       = "vpn_down"
	ReasonGatewaySilent = "gateway_silent"
)

type Burst struct {
	Start   time.Time
	Members []string
}

type DeviceStatus struct {
	ProbeSample   Sample         `json:"-"`
	LatencyLoss   LatencyMetrics `json:"-"`
	Address       string         `json:"-"`
	InMaintenance bool           `json:"in_maintenance,omitempty"`
	State         State          `json:"state"`
	Since         time.Time      `json:"since"`
	LastReply     time.Time      `json:"last_reply"`
	CheckedAt     time.Time      `json:"checked_at"`
	ScheduledAt   time.Time      `json:"-"`
}
type Snapshot struct {
	Devices          map[string]DeviceStatus
	Network          Network
	NetworkSince     time.Time
	Reason           string
	ReasonInterface  string
	EdgeDownSince    time.Time
	GatewayDownSince time.Time
	Bursts           []Burst
}
type Inventory interface {
	Targets(context.Context) (string, []Target, bool)
}
type Prober interface {
	Probe(context.Context, string) Outcome
}
type LocalNetwork interface {
	Online() bool
	Gateway() string
}
