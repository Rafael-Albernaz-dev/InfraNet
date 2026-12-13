package ipc

import (
	"context"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type InspectDeviceView struct {
	DeviceID  string                   `json:"device_id"`
	Role      equipment.Role           `json:"role"`
	State     string                   `json:"state"`
	Resources *InspectResources        `json:"resources,omitempty"`
	Radio     *InspectRadioSummary     `json:"radio,omitempty"`
	PPPoE     *equipment.PPSummary     `json:"pppoe,omitempty"`
	Sources   map[string]InspectSource `json:"sources"`
	LastError *InspectDeviceError      `json:"last_error,omitempty"`
}

type InspectSource struct {
	At         string `json:"at"`
	AgeSeconds int64  `json:"age_seconds"`
	Source     string `json:"source"`
}

type InspectResources struct {
	CPU         int    `json:"cpu_percent"`
	FreeMemory  uint64 `json:"free_memory_bytes"`
	TotalMemory uint64 `json:"total_memory_bytes"`
	UptimeNS    *int64 `json:"uptime_ns,omitempty"`
}

type InspectRadioSummary struct {
	Family    equipment.RadioFamily `json:"family"`
	Clients   *int                  `json:"clients,omitempty"`
	SSID      string                `json:"ssid,omitempty"`
	Frequency *float64              `json:"frequency,omitempty"`
	Noise     *float64              `json:"noise,omitempty"`
	Signal    *float64              `json:"signal,omitempty"`
	CCQ       *float64              `json:"ccq,omitempty"`
}

func (s *Server) dispatchInspectDiagnostics(ctx context.Context, uid uint32, q Request, owner string) Response {
	switch q.Op {
	case "inspect.probe-start", "inspect.exec-start":
		return s.inspectProbeStart(ctx, uid, q, owner)
	case "inspect.probe-status":
		return s.inspectProbeStatus(ctx, uid, q, owner)
	case "inspect.ssh", "inspect.view":
		return s.inspectDeviceDiagnostics(ctx, uid, q, owner)
	case inspectDBStatsOp:
		return s.inspectDBStats(ctx, uid, q, owner)
	case "inspect.atlas-preview":
		return s.inspectAtlasPreview(ctx, uid, q, owner)
	default:
		return inspectError(q, foundation.Invalid)
	}
}

func (s *Server) inspectDeviceDiagnostics(ctx context.Context, uid uint32, q Request, owner string) Response {
	scope := inspectScopeFromRequest(q, owner)
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	if s.equipment == nil {
		return inspectError(q, foundation.Unavailable)
	}
	dev, code := s.findInspectDevice(ctx, uid, scope, q.Inspect.DeviceID)
	if code != equipment.OK {
		return inspectError(q, foundation.Code(code))
	}
	st := s.ensureInspect()
	st.mu.Lock()
	hooks, recorded := st.hooks, st.errors[inspectDeviceKey(q, dev.ID)]
	st.mu.Unlock()
	if q.Op == "inspect.ssh" {
		if hooks.Registry == nil {
			return inspectError(q, foundation.Unavailable)
		}
		snapshot := hooks.Registry.InspectSSH(dev.ID)
		return s.finishInspectDiagnostics(ctx, uid, q, scope, &InspectView{SSH: &snapshot})
	}
	view := projectInspectDevice(dev, recorded, time.Now())
	if dev.Role != equipment.RoleConcentrator && hooks.RadioCurrent != nil {
		// ignored: the summary uses the saved reading; it does not expose the driver settings.
		reading, _, code := hooks.RadioCurrent(ctx, scope.Profile, dev.ID)
		if code != equipment.OK {
			return inspectError(q, foundation.Code(code))
		}
		if reading != nil {
			view.setRadio(reading, time.Now())
		}
	}
	return s.finishInspectDiagnostics(ctx, uid, q, scope, &InspectView{Device: &view})
}

func projectInspectDevice(dev equipment.Device, recorded InspectDeviceError, now time.Time) InspectDeviceView {
	summary := summarizeInspectDevice(dev, recorded, 0, false)
	view := InspectDeviceView{DeviceID: dev.ID, Role: dev.Role, State: summary.State, PPPoE: dev.PPPoE,
		Sources: map[string]InspectSource{}}
	if summary.LastError != "" {
		view.LastError = safeInspectError(summary)
	}
	if dev.Result != nil {
		r := dev.Result
		view.Resources = &InspectResources{CPU: r.CPU, FreeMemory: r.FreeMemory, TotalMemory: r.TotalMemory, UptimeNS: r.UptimeNS}
		view.addSource("resources", r.At, "leitura de equipamento", now)
	}
	if dev.Live != nil {
		view.addSource("collector", dev.Live.At, "coleta", now)
	}
	if dev.Pulse != nil {
		view.addSource("presence", dev.Pulse.CheckedAt, "ping", now)
	}
	if dev.PPPoE != nil {
		view.addSource("pppoe", dev.PPPoE.At, "coleta", now)
	}
	return view
}

func safeInspectError(summary InspectDeviceSummary) *InspectDeviceError {
	out := &InspectDeviceError{Code: summary.LastError, At: summary.LastErrorAt}
	switch summary.LastErrorReason {
	case "exit", "stderr", "markers", "cpu", "registration-count", "client-parse",
		"cpe-parse", "monitor-count", "monitor-status", "identity-changed", "key", "mac", "link":
		out.Reason = summary.LastErrorReason
	}
	return out
}

func (v *InspectDeviceView) addSource(key, at, source string, now time.Time) {
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
		v.Sources[key] = InspectSource{At: at, AgeSeconds: max(0, int64(now.Sub(t)/time.Second)), Source: source}
	}
}

func (v *InspectDeviceView) setRadio(r *equipment.RadioReading, now time.Time) {
	summary := &InspectRadioSummary{Family: r.Family}
	source := string(r.Source)
	if source == "" {
		source = string(equipment.TransportSSH)
	}
	v.addSource("radio", r.At, source, now)
	if r.Perspective == "AP" {
		total := len(r.Clients)
		summary.Clients = &total
		summary.Signal = meanInspectMetric(r.Clients, "signal")
		summary.CCQ = meanInspectMetric(r.Clients, "ccq", "ccq_tx")
		registration := r.RegistrationAt
		if registration == "" {
			registration = r.At
		}
		v.addSource("registration", registration, source, now)
	} else {
		summary.Signal = inspectMetric(r.Metrics, "signal")
		summary.CCQ = inspectMetric(r.Metrics, "ccq", "ccq_tx")
	}
	if iface := inspectPrimaryInterface(r.Interfaces); iface != nil {
		if iface.SSID != "" {
			summary.SSID = "ssid01"
		}
		summary.Frequency = inspectMetric(iface.Metrics, "frequency")
		summary.Noise = inspectMetric(iface.Metrics, "noise")
	}
	v.Radio = summary
}

func inspectPrimaryInterface(interfaces []equipment.RadioInterface) *equipment.RadioInterface {
	for i := range interfaces {
		if interfaces[i].Master == "" {
			return &interfaces[i]
		}
	}
	if len(interfaces) != 0 {
		return &interfaces[0]
	}
	return nil
}

func inspectMetric(metrics []equipment.RadioMetric, names ...string) *float64 {
	for _, name := range names {
		for _, m := range metrics {
			if m.Name == name && m.Quality == "observed" {
				return &m.Value
			}
		}
	}
	return nil
}

func meanInspectMetric(clients []equipment.RadioClient, names ...string) *float64 {
	sum, count := 0.0, 0
	for _, client := range clients {
		if value := inspectMetric(client.Metrics, names...); value != nil {
			sum += *value
			count++
		}
	}
	if count == 0 {
		return nil
	}
	mean := sum / float64(count)
	return &mean
}

type InspectProbeReport struct {
	*routerssh.ProbeResult
	Available []string `json:"available,omitempty"`
}

func (c *InspectClient) Probe(ctx context.Context, target, name string) (InspectProbeReport, foundation.Code) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	in, code := c.inspectDiagnosticTarget(ctx, target)
	if code != foundation.OK {
		return InspectProbeReport{}, code
	}
	in.Probe = strings.ToLower(strings.TrimSpace(name))
	view, code := c.inspectDiagnosticCall(ctx, "inspect.probe-start", in)
	if code != foundation.OK {
		return InspectProbeReport{}, code
	}
	if len(view.Probes) > 0 {
		return InspectProbeReport{Available: view.Probes}, foundation.Invalid
	}
	return c.pollInspectProbe(ctx, view.ProbeJobID)
}

func (c *InspectClient) pollInspectProbe(ctx context.Context, id string) (InspectProbeReport, foundation.Code) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return InspectProbeReport{}, foundation.Deadline
		case <-ticker.C:
			view, code := c.inspectDiagnosticCall(ctx, "inspect.probe-status", &InspectInput{JobID: id})
			if code != foundation.OK {
				return InspectProbeReport{}, code
			}
			if view.ProbeResult != nil {
				return InspectProbeReport{ProbeResult: view.ProbeResult}, foundation.OK
			}
		}
	}
}

func (c *InspectClient) SSH(ctx context.Context, target string) (*routerssh.SSHSnapshot, foundation.Code) {
	view, code := c.inspectTargetCall(ctx, "inspect.ssh", target)
	return view.SSH, code
}

func (c *InspectClient) View(ctx context.Context, target string) (*InspectDeviceView, foundation.Code) {
	view, code := c.inspectTargetCall(ctx, "inspect.view", target)
	return view.Device, code
}

func (c *InspectClient) inspectTargetCall(ctx context.Context, op, target string) (InspectView, foundation.Code) {
	in, code := c.inspectDiagnosticTarget(ctx, target)
	if code != foundation.OK {
		return InspectView{}, code
	}
	return c.inspectDiagnosticCall(ctx, op, in)
}

func (c *InspectClient) inspectDiagnosticTarget(ctx context.Context, target string) (*InspectInput, foundation.Code) {
	// ignored: only inventory devices are needed to resolve the target.
	devs, _, _, code := c.listRawDevices(ctx)
	if code != foundation.OK {
		return nil, code
	}
	// ignored: diagnostic calls use the opaque ID, not the CPE ordinal.
	d, _, ok := resolveInspectTargetDevice(devs, target)
	if !ok {
		return nil, foundation.Invalid
	}
	return &InspectInput{DeviceID: d.ID}, foundation.OK
}

func (c *InspectClient) inspectDiagnosticCall(ctx context.Context, op string, in *InspectInput) (InspectView, foundation.Code) {
	r := c.authCall(ctx, Request{Op: op, Inspect: in})
	if r.Code != foundation.OK {
		return InspectView{}, r.Code
	}
	if r.Data == nil || r.Data.Inspect == nil {
		return InspectView{}, foundation.Unavailable
	}
	return *r.Data.Inspect, foundation.OK
}
