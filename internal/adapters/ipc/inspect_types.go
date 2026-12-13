package ipc

import (
	"encoding/json"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/terminal"
)

var inspectFields = map[string][]string{
	"inspect.status":              {},
	"inspect.login":               {"password"},
	"inspect.resume":              {"grant"},
	"inspect.logout":              {},
	"inspect.conns":               {},
	"inspect.events":              {"device_id", "since_seconds", "kind", "network"},
	"inspect.exec-start":          {"device_id", "command"},
	"inspect.probe-start":         {"device_id", "probe"},
	"inspect.probe-status":        {"job_id"},
	"inspect.ssh":                 {"device_id"},
	"inspect.view":                {"device_id"},
	"inspect.log":                 {"device_id", "category", "problems", "since_seconds"},
	"inspect.radio-golden-start":  {"device_id"},
	"inspect.radio-golden-status": {"job_id"},
	"inspect.atlas-preview":       {},
	collectorSmokeOp:              {},
}

// ignored: only membership in inspectFields is needed.
func isInspect(op string) bool { _, ok := inspectFields[op]; return ok }

type InspectInput struct {
	Command      string `json:"command,omitempty"`
	Probe        string `json:"probe,omitempty"`
	Network      bool   `json:"network,omitempty"`
	DeviceID     string `json:"device_id,omitempty"`
	JobID        string `json:"job_id,omitempty"`
	SinceSeconds int64  `json:"since_seconds,omitempty"`
	Kind         string `json:"kind,omitempty"`
	Category     string `json:"category,omitempty"`
	Problems     bool   `json:"problems,omitempty"`
	Password     string `json:"password,omitempty"`
	Grant        string `json:"grant,omitempty"`
}

type InspectStatus struct {
	Service          string `json:"service"`
	Version          string `json:"version"`
	Instance         string `json:"instance_id"`
	CompanyID        string `json:"company_id,omitempty"`
	CompanyName      string `json:"company_name,omitempty"`
	HeartbeatSeconds int64  `json:"heartbeat_seconds"`
	VaultAvailable   bool   `json:"vault_available"`
	Authenticated    bool   `json:"authenticated"`
}

type InspectFirstSample struct {
	Scope     string `json:"scope,omitempty"`
	Source    string `json:"source,omitempty"`
	ElapsedMS int64  `json:"elapsed_ms"`
	At        string `json:"at,omitempty"`
}

type InspectConn struct {
	FirstSample    *InspectFirstSample `json:"first_sample,omitempty"`
	DeviceID       string              `json:"device_id"`
	DeviceName     string              `json:"device_name,omitempty"`
	Address        string              `json:"address,omitempty"`
	OpenedAt       string              `json:"opened_at,omitempty"`
	ActiveChannels int                 `json:"active_channels"`
	Reopens        int                 `json:"reopens"`
	ReopenReason   string              `json:"reopen_reason,omitempty"`
	LastError      string              `json:"last_error,omitempty"`
	LastErrorAt    string              `json:"last_error_at,omitempty"`
	Open           bool                `json:"open"`
	Serialized     bool                `json:"serialized,omitempty"`
}

type InspectEvent struct {
	State    equipment.EventState `json:"state,omitempty"`
	Kind     string               `json:"kind"`
	DeviceID string               `json:"device_id"`
	At       string               `json:"at"`
	EndedAt  string               `json:"ended_at,omitempty"`
	Login    string               `json:"login,omitempty"`
	Reason   string               `json:"reason,omitempty"`
	Count    uint64               `json:"count,omitempty"`
}

type InspectDeviceError struct {
	Code   string `json:"code"`
	Reason string `json:"reason,omitempty"`
	At     string `json:"at,omitempty"`
}

type InspectAuditEntry struct {
	profile string
	UID     uint32          `json:"uid"`
	Peer    string          `json:"peer"`
	At      string          `json:"at"`
	Op      string          `json:"op"`
	Code    foundation.Code `json:"code"`
}

type InspectStage struct {
	Name       string `json:"name"`
	DurationMS int64  `json:"duration_ms"`
}

type InspectView struct {
	CollectorSmoke *CollectorSmokeSnapshot       `json:"collector_smoke,omitempty"`
	ProbeJobID     string                        `json:"probe_job_id,omitempty"`
	ProbeResult    *routerssh.ProbeResult        `json:"probe_result,omitempty"`
	Probes         []string                      `json:"probes,omitempty"`
	SSH            *routerssh.SSHSnapshot        `json:"ssh,omitempty"`
	Device         *InspectDeviceView            `json:"device,omitempty"`
	Status         *InspectStatus                `json:"status,omitempty"`
	Conns          []InspectConn                 `json:"conns,omitempty"`
	Events         []InspectEvent                `json:"events,omitempty"`
	Log            []equipment.LogRow            `json:"log,omitempty"`
	Errors         map[string]InspectDeviceError `json:"errors,omitempty"`
	Audit          []InspectAuditEntry           `json:"audit,omitempty"`
	Golden         string                        `json:"golden,omitempty"`
	GoldenJobID    string                        `json:"golden_job_id,omitempty"`
	GoldenDone     bool                          `json:"golden_done,omitempty"`
	GoldenCaptured bool                          `json:"golden_captured,omitempty"`
	GoldenCode     string                        `json:"golden_code,omitempty"`
	GoldenReason   string                        `json:"golden_reason,omitempty"`
	AtlasPreview   *InspectAtlasPreview          `json:"atlas_preview,omitempty"`
}

func validateInspect(b []byte, q Request, fields map[string]json.RawMessage) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	if len(b) > MaxFrame || q.Inspect == nil || len(q.Capability) != 64 {
		return q, foundation.Invalid
	}
	allowed := map[string]bool{
		"version": true, "request_id": true, "op": true,
		"capability": true, "contract_revision": true, "inspect": true,
		"session": true, "profile_id": true, "activation_id": true,
		"expected_profile": true, "expected_activation": true,
	}
	for k := range fields {
		if !allowed[k] {
			return q, foundation.Invalid
		}
	}
	if !strictPPObject(fields["inspect"], inspectFields[q.Op]) {
		return q, foundation.Invalid
	}
	var in InspectInput
	if strict(fields["inspect"], &in) != nil || !validInspectInput(q.Op, in) {
		return q, foundation.Invalid
	}
	q.Inspect = &in
	return q, foundation.OK
}

func validInspectInput(op string, in InspectInput) bool {
	switch op {
	case "inspect.login":
		return len(in.Password) > 0 && len(in.Password) <= 256
	case "inspect.resume":
		return len(in.Grant) == 64
	case "inspect.events":
		return validInspectEvents(in)
	case "inspect.log":
		return access.ValidCompanyID(in.DeviceID) && in.SinceSeconds >= 0 && validLogCategory(in.Category)
	case "inspect.exec-start":
		return validInspectCommand(in)
	case "inspect.probe-start":
		return access.ValidCompanyID(in.DeviceID) && len(in.Probe) > 0 && len(in.Probe) <= 64
	case "inspect.radio-golden-start", "inspect.ssh", "inspect.view":
		return access.ValidCompanyID(in.DeviceID)
	case "inspect.radio-golden-status", "inspect.probe-status":
		return access.ValidCompanyID(in.JobID)
	default:
		return true
	}
}

func validInspectEvents(in InspectInput) bool {
	hasTarget := access.ValidCompanyID(in.DeviceID) || (in.Network && in.DeviceID == "")
	return hasTarget && in.SinceSeconds >= 0 && len(in.Kind) <= 64
}

func validInspectCommand(in InspectInput) bool {
	return access.ValidCompanyID(in.DeviceID) && len(in.Command) > 0 && len(in.Command) <= terminal.MaxCommandBytes
}
