package aidiag

import (
	"context"
	"strings"
	"time"

	"infradesktop/internal/adapters/ipc"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

// MemoryReader is an in-memory NetworkReader for deterministic unit and acceptance tests.
type MemoryReader struct {
	Devices    []equipment.Device
	Events     []domaidiag.StoredEvent
	Logs       []equipment.LogRow
	Health     map[string]*domaidiag.StoredHealth
	Sessions   []domaidiag.StoredPPPoESession
	Presence   []domaidiag.StoredPresence
	LiveOut    map[string]string
	ExtraTerms []KnownTerm
}

func NewMemoryReader(devices ...equipment.Device) *MemoryReader {
	presence := make([]domaidiag.StoredPresence, 0, len(devices))
	for _, d := range devices {
		state, since, lat := "unknown", "", 0.0
		if d.Pulse != nil {
			state, since = d.Pulse.State, d.Pulse.Since
			if d.Pulse.LatencyMS != nil {
				lat = *d.Pulse.LatencyMS
			}
		}
		presence = append(presence, domaidiag.StoredPresence{
			DeviceID: d.ID, State: state, Since: since, LatencyMS: lat, Active: d.Active,
		})
	}
	return &MemoryReader{
		Devices:  devices,
		Health:   map[string]*domaidiag.StoredHealth{},
		Presence: presence,
		LiveOut:  map[string]string{},
	}
}

func (m *MemoryReader) ListDevices(_ context.Context, _ string) ([]equipment.Device, domaidiag.Code) {
	return m.Devices, domaidiag.CodeOK
}

func (m *MemoryReader) ListEvents(
	_ context.Context, _, deviceID string, _ time.Duration, kind string,
) ([]domaidiag.StoredEvent, domaidiag.Code) {
	var out []domaidiag.StoredEvent
	for _, ev := range m.Events {
		if deviceID != "" && ev.DeviceID != deviceID {
			continue
		}
		if kind != "" && ev.Kind != kind {
			continue
		}
		out = append(out, ev)
	}
	return out, domaidiag.CodeOK
}

func (m *MemoryReader) ListLog(
	_ context.Context, _, _ string, _ time.Duration, category string, problems bool,
) ([]equipment.LogRow, domaidiag.Code) {
	var out []equipment.LogRow
	for _, row := range m.Logs {
		if category != "" && row.Category != category {
			continue
		}
		if problems && !strings.EqualFold(row.Severity, "error") && !strings.EqualFold(row.Severity, "warning") {
			continue
		}
		out = append(out, row)
	}
	return out, domaidiag.CodeOK
}

func (m *MemoryReader) ReadHealth(_ context.Context, _, deviceID string) (*domaidiag.StoredHealth, domaidiag.Code) {
	if h, ok := m.Health[deviceID]; ok {
		return h, domaidiag.CodeOK
	}
	return &domaidiag.StoredHealth{DeviceID: deviceID, Counts: map[string]int{}}, domaidiag.CodeOK
}

func (m *MemoryReader) ListPPPoESessions(_ context.Context, _, deviceID string) ([]domaidiag.StoredPPPoESession, domaidiag.Code) {
	var out []domaidiag.StoredPPPoESession
	for _, sess := range m.Sessions {
		if deviceID != "" && sess.DeviceID != deviceID {
			continue
		}
		out = append(out, sess)
	}
	return out, domaidiag.CodeOK
}

func (m *MemoryReader) ListPresence(_ context.Context, _ string) ([]domaidiag.StoredPresence, domaidiag.Code) {
	return m.Presence, domaidiag.CodeOK
}

func (m *MemoryReader) RunLiveCommand(_ context.Context, _, _ string, spec domaidiag.LiveCommandSpec) (string, domaidiag.Code) {
	if out, ok := m.LiveOut[spec.ID]; ok {
		return out, domaidiag.CodeOK
	}
	return "cpu-load: 12%", domaidiag.CodeOK
}

func (m *MemoryReader) KnownTerms(_ context.Context, _ string) []KnownTerm {
	return m.ExtraTerms
}

// IPCReader adapts ipc.InspectClient to domaidiag.NetworkReader for the live desktop/collector daemon.
type IPCReader struct {
	client func() *ipc.InspectClient
}

func NewIPCReader(client func() *ipc.InspectClient) *IPCReader {
	return &IPCReader{client: client}
}

func (r *IPCReader) ListDevices(ctx context.Context, _ string) ([]equipment.Device, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	rows, code := c.Devices(ctx, "", "", true)
	if code != foundation.OK {
		return nil, mapFoundationCode(code)
	}
	out := make([]equipment.Device, 0, len(rows))
	for _, row := range rows {
		lat := row.LatencyMS
		out = append(out, equipment.Device{
			ID:      row.ID,
			Name:    row.Name,
			Address: row.Address,
			Port:    row.Port,
			Role:    equipment.Role(row.Role),
			Active:  row.Active,
			Pulse: &equipment.PulseStatus{
				State:     row.State,
				Since:     row.Since,
				LatencyMS: &lat,
			},
		})
	}
	return out, domaidiag.CodeOK
}

func (r *IPCReader) ListEvents(
	ctx context.Context, _, deviceID string, since time.Duration, kind string,
) ([]domaidiag.StoredEvent, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	var rows []ipc.InspectEvent
	var code foundation.Code
	if deviceID == "" {
		rows, code = c.NetworkEvents(ctx, "", since, kind)
	} else {
		rows, code = c.Events(ctx, deviceID, since, kind, false)
	}
	if code != foundation.OK {
		return nil, mapFoundationCode(code)
	}
	out := make([]domaidiag.StoredEvent, 0, len(rows))
	for _, ev := range rows {
		out = append(out, domaidiag.StoredEvent{
			Kind: ev.Kind, DeviceID: ev.DeviceID, At: ev.At, EndedAt: ev.EndedAt,
			Login: ev.Login, Reason: ev.Reason, Count: ev.Count,
		})
	}
	return out, domaidiag.CodeOK
}

func (r *IPCReader) ListLog(
	ctx context.Context, _, deviceID string, since time.Duration, category string, problems bool,
) ([]equipment.LogRow, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	rows, code := c.Log(ctx, deviceID, since, category, problems)
	if code != foundation.OK {
		return nil, mapFoundationCode(code)
	}
	return rows, domaidiag.CodeOK
}

func (r *IPCReader) ReadHealth(ctx context.Context, _, deviceID string) (*domaidiag.StoredHealth, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	detail, code := c.Device(ctx, deviceID, false)
	if code != foundation.OK || detail == nil {
		return nil, mapFoundationCode(code)
	}
	return &domaidiag.StoredHealth{
		DeviceID: detail.ID, Model: detail.Model, Version: detail.Version,
		Uptime: detail.Uptime, LastReboot: detail.LastReboot, CPU: detail.CPU, Counts: detail.Counts,
	}, domaidiag.CodeOK
}

func (r *IPCReader) ListPPPoESessions(ctx context.Context, _, deviceID string) ([]domaidiag.StoredPPPoESession, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	if deviceID == "" {
		return []domaidiag.StoredPPPoESession{}, domaidiag.CodeOK
	}
	detail, code := c.Device(ctx, deviceID, true)
	if code != foundation.OK || detail == nil {
		return nil, mapFoundationCode(code)
	}
	out := make([]domaidiag.StoredPPPoESession, 0, len(detail.RawSessions))
	for _, line := range detail.RawSessions {
		out = append(out, domaidiag.StoredPPPoESession{
			DeviceID: deviceID, Login: strings.TrimSpace(line), State: "active",
		})
	}
	return out, domaidiag.CodeOK
}

func (r *IPCReader) ListPresence(ctx context.Context, _ string) ([]domaidiag.StoredPresence, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	rows, code := c.Devices(ctx, "", "", true)
	if code != foundation.OK {
		return nil, mapFoundationCode(code)
	}
	out := make([]domaidiag.StoredPresence, 0, len(rows))
	for _, row := range rows {
		out = append(out, domaidiag.StoredPresence{
			DeviceID: row.ID, State: row.State, Since: row.Since, LatencyMS: row.LatencyMS, Active: row.Active,
		})
	}
	return out, domaidiag.CodeOK
}

func (r *IPCReader) RunLiveCommand(
	ctx context.Context, _, deviceID string, spec domaidiag.LiveCommandSpec,
) (string, domaidiag.Code) {
	c := r.client()
	defer c.Close()
	report, code := c.Exec(ctx, deviceID, spec.Command)
	if code != foundation.OK || report.ProbeResult == nil {
		return "", mapFoundationCode(code)
	}
	if report.ProbeResult.Code != equipment.OK && report.ProbeResult.Code != equipment.Partial {
		return "", domaidiag.CodeUnavailable
	}
	return report.ProbeResult.Text, domaidiag.CodeOK
}

func mapFoundationCode(code foundation.Code) domaidiag.Code {
	switch code {
	case foundation.OK:
		return domaidiag.CodeOK
	case foundation.Unauthenticated:
		return domaidiag.CodeUnauthenticated
	case foundation.Invalid:
		return domaidiag.CodeInvalid
	default:
		return domaidiag.CodeUnavailable
	}
}
