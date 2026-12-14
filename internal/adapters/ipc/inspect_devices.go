package ipc

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"io"
	"os"
	"strings"
	"time"
)

func (c *InspectClient) listRawDevices(
	ctx context.Context,
) ([]equipment.Device, []equipment.Group, map[string]InspectDeviceError, foundation.Code) {
	return c.listRawDevicesWithRetry(ctx, true)
}

func (c *InspectClient) listRawDevicesWithRetry(
	ctx context.Context, retry bool,
) ([]equipment.Device, []equipment.Group, map[string]InspectDeviceError, foundation.Code) {
	var all []equipment.Device
	var groups []equipment.Group
	cursor := 0
	for {
		r := c.authCallWithRetry(ctx, Request{
			Op: "inventory.list", Equipment: &EquipmentInput{All: true, Cursor: cursor},
		}, retry)
		if r.Code != foundation.OK || r.Data == nil || r.Data.Equipment == nil {
			return nil, nil, nil, r.Code
		}
		if cursor == 0 {
			groups = r.Data.Equipment.Groups
		}
		all = append(all, r.Data.Equipment.Devices...)
		if r.Data.Equipment.Next == 0 {
			break
		}
		cursor = r.Data.Equipment.Next
	}
	errs := c.fetchDeviceErrors(ctx)
	return all, groups, errs, foundation.OK
}

func (c *InspectClient) fetchDeviceErrors(ctx context.Context) map[string]InspectDeviceError {
	out := map[string]InspectDeviceError{}
	r := c.exchange(ctx, Request{Op: "inspect.conns", Session: c.session, Inspect: &InspectInput{}})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Inspect == nil {
		return out
	}
	for _, conn := range r.Data.Inspect.Conns {
		if conn.LastError != "" {
			out[conn.DeviceID] = InspectDeviceError{
				Code: conn.LastError, Reason: conn.ReopenReason, At: conn.LastErrorAt,
			}
		}
	}
	for k, v := range r.Data.Inspect.Errors {
		out[k] = v
	}
	return out
}

func (c *InspectClient) Devices(
	ctx context.Context, roleFilter, groupFilter string, raw bool,
) ([]InspectDeviceSummary, foundation.Code) {
	devs, groups, errs, code := c.listRawDevices(ctx)
	if code != foundation.OK {
		return nil, code
	}
	out := []InspectDeviceSummary{}
	cpeCounter := 0
	for _, d := range devs {
		if d.CPELogin != nil {
			cpeCounter++
		}
		if !matchesInspectDeviceFilter(d, groups, roleFilter, groupFilter) {
			continue
		}
		out = append(out, summarizeInspectDevice(d, errs[d.ID], cpeCounter, raw))
	}
	return out, foundation.OK
}

func matchesInspectDeviceFilter(
	d equipment.Device, groups []equipment.Group, roleFilter, groupFilter string,
) bool {
	if roleFilter != "" && !strings.EqualFold(string(d.Role), strings.TrimSpace(roleFilter)) {
		return false
	}
	gf := strings.TrimSpace(groupFilter)
	if gf == "" {
		return true
	}
	if strings.EqualFold(d.GroupID, gf) || strings.EqualFold(d.GroupPath, gf) {
		return true
	}
	for _, g := range groups {
		path := equipment.GroupPath(groups, g.ID)
		if strings.EqualFold(g.ID, gf) || strings.EqualFold(g.Name, gf) || strings.EqualFold(path, gf) {
			if equipment.GroupIncludes(groups, g.ID, d.GroupID) {
				return true
			}
		}
	}
	return false
}

func summarizeInspectDevice(
	d equipment.Device, recorded InspectDeviceError, cpeOrd int, raw bool,
) InspectDeviceSummary {
	name, addr := d.Name, d.Address
	if d.CPELogin != nil && !raw {
		name = fmt.Sprintf("cliente%02d", max(1, cpeOrd))
		addr = "redacted"
	}
	state, since := "unknown", ""
	var latency float64
	if d.Pulse != nil {
		if d.Pulse.State != "" {
			state = d.Pulse.State
		}
		since = d.Pulse.Since
		if d.Pulse.LatencyMS != nil {
			latency = *d.Pulse.LatencyMS
		}
	}
	errCode, errReason, errAt := deriveInspectDeviceError(d, recorded)
	if d.Active && d.AccessFailure != nil && d.AccessFailure.Code == equipment.RadioCodeCPESearching {
		state = equipment.DeviceStateSearching
		errCode, errReason, errAt = string(d.AccessFailure.Code), d.AccessFailure.IdentityMismatch, d.AccessFailure.At
	} else if d.Active && state == "ONLINE" && d.AccessFailure != nil {
		state = equipment.DeviceStateNoAccess
		errCode, errReason, errAt = string(d.AccessFailure.Code), string(d.AccessFailure.Code), d.AccessFailure.At
	}
	return InspectDeviceSummary{
		ID:              d.ID,
		Name:            name,
		Address:         addr,
		Port:            d.Port,
		Role:            string(d.Role),
		Group:           d.GroupPath,
		State:           state,
		Since:           since,
		LastReadAt:      latestDeviceReadAt(d),
		LastError:       errCode,
		LastErrorReason: errReason,
		LastErrorAt:     errAt,
		Active:          d.Active,
		SubscriberCPE:   d.CPELogin != nil,
		LatencyMS:       latency,
	}
}

func latestDeviceReadAt(d equipment.Device) string {
	var candidates []string
	if d.Live != nil && d.Live.At != "" {
		candidates = append(candidates, d.Live.At)
	}
	if d.Result != nil && d.Result.At != "" {
		candidates = append(candidates, d.Result.At)
	}
	if d.MonitoringAt != "" {
		candidates = append(candidates, d.MonitoringAt)
	}
	if d.PPPoE != nil && d.PPPoE.At != "" {
		candidates = append(candidates, d.PPPoE.At)
	}
	if d.RadioSummary != nil && d.RadioSummary.At != "" {
		candidates = append(candidates, d.RadioSummary.At)
	}
	if d.Config != nil && d.Config.At != "" {
		candidates = append(candidates, d.Config.At)
	}
	best := ""
	for _, s := range candidates {
		if s > best {
			best = s
		}
	}
	return best
}

func deriveInspectDeviceError(d equipment.Device, recorded InspectDeviceError) (string, string, string) {
	if recorded.Code != "" {
		reason := recorded.Reason
		if reason == "" {
			reason = recorded.Code
		}
		return recorded.Code, reason, recorded.At
	}
	if d.LastAttempt != nil && d.LastAttempt.Code != "" && d.LastAttempt.Code != equipment.OK && d.LastAttempt.State == "FAILED" {
		code := string(d.LastAttempt.Code)
		return code, code, d.LastAttempt.At
	}
	if d.Live != nil && d.Live.Fault != "" {
		switch d.Live.Fault {
		case "refused":
			return string(equipment.RadioCodeRemoteAuthFailed), "refused", d.Live.At
		case "key_changed":
			return string(equipment.TrustChanged), "key_changed", d.Live.At
		case "lost":
			return string(equipment.RadioCodeSSHConnectionLost), "lost", d.Live.At
		default:
			return d.Live.Fault, d.Live.Fault, d.Live.At
		}
	}
	return "", "", ""
}

var inspectAmbiguousOut io.Writer = os.Stderr

type inspectTargetMatch struct {
	device equipment.Device
	cpeOrd int
}

func resolveInspectTargetDevice(devs []equipment.Device, target string) (equipment.Device, int, bool) {
	q := strings.TrimSpace(target)
	if q == "" {
		return equipment.Device{}, 0, false
	}
	lower := strings.ToLower(q)
	var exact, partial []inspectTargetMatch
	cpeOrd := 0
	for _, d := range devs {
		if d.CPELogin != nil {
			cpeOrd++
		}
		if d.ID == q {
			return d, cpeOrd, true
		}
		m := inspectTargetMatch{device: d, cpeOrd: cpeOrd}
		if d.Address == q || strings.EqualFold(d.Name, q) || strings.EqualFold(d.Identity, q) {
			exact = append(exact, m)
			continue
		}
		if strings.Contains(strings.ToLower(d.Name), lower) || strings.Contains(strings.ToLower(d.Identity), lower) {
			partial = append(partial, m)
		}
	}
	if len(exact) > 0 {
		return selectUniqueInspectTarget(q, exact)
	}
	return selectUniqueInspectTarget(q, partial)
}

func selectUniqueInspectTarget(target string, candidates []inspectTargetMatch) (equipment.Device, int, bool) {
	if len(candidates) == 0 {
		return equipment.Device{}, 0, false
	}
	if len(candidates) == 1 {
		return candidates[0].device, candidates[0].cpeOrd, true
	}
	var active []inspectTargetMatch
	for _, m := range candidates {
		if m.device.Active {
			active = append(active, m)
		}
	}
	if len(active) == 1 {
		return active[0].device, active[0].cpeOrd, true
	}
	ambiguous := active
	if len(ambiguous) == 0 {
		ambiguous = candidates
	}
	writeAmbiguousInspectTargets(target, ambiguous)
	return equipment.Device{}, 0, false
}

func writeAmbiguousInspectTargets(target string, candidates []inspectTargetMatch) {
	out := inspectAmbiguousOut
	if out == nil {
		out = os.Stderr
	}
	// ignored: stderr write failure cannot change the INVALID_REQUEST rejection.
	_, _ = fmt.Fprintf(out, "ambiguous target %q:\n", target)
	for _, m := range candidates {
		name := m.device.Name
		if m.device.CPELogin != nil {
			name = fmt.Sprintf("cliente%02d", max(1, m.cpeOrd))
		}
		// ignored: stderr write failure cannot change the INVALID_REQUEST rejection.
		_, _ = fmt.Fprintf(out, "  %s\t%s\n", m.device.ID, name)
	}
}

func (c *InspectClient) Device(ctx context.Context, target string, raw bool) (*InspectDeviceDetail, foundation.Code) {
	// ignored: groups are only needed by list filtering, not single-device resolution.
	devs, _, errs, code := c.listRawDevices(ctx)
	if code != foundation.OK {
		return nil, code
	}
	d, cpeOrd, ok := resolveInspectTargetDevice(devs, target)
	if !ok {
		return nil, foundation.Invalid
	}
	var effectivePolicy *equipment.PulsePolicy
	if r := c.authCall(ctx, Request{Op: "inventory.get", Equipment: &EquipmentInput{ID: d.ID}}); r.Code == foundation.OK &&
		r.Data != nil && r.Data.Equipment != nil && r.Data.Equipment.Device != nil {
		full := *r.Data.Equipment.Device
		full.Pulse, full.Live, full.GroupPath = d.Pulse, d.Live, d.GroupPath
		d = full
		if policy := r.Data.Equipment.PulsePolicy; policy != nil {
			effectivePolicy = &policy.Effective
		}
	}
	detail := &InspectDeviceDetail{
		InspectDeviceSummary: summarizeInspectDevice(d, errs[d.ID], cpeOrd, raw),
		LastReboot:           d.LastReboot,
		PulsePolicy:          effectivePolicy,
		Counts:               map[string]int{},
	}
	c.populateDeviceModelAndHealth(d, detail)
	c.populateDevicePPPoECounts(ctx, d, detail, raw)
	c.populateDeviceRadioCounts(ctx, d, detail, raw)
	c.populateDeviceConfigCounts(ctx, d.ID, detail)
	return detail, foundation.OK
}

func (c *InspectClient) populateDeviceModelAndHealth(d equipment.Device, detail *InspectDeviceDetail) {
	if d.Result != nil {
		detail.Model = d.Result.Board
		detail.Version = d.Result.Version
		detail.Uptime = d.Result.Uptime
		cpu := d.Result.CPU
		detail.CPU = &cpu
		detail.Counts["interfaces"] = len(d.Result.Interfaces)
	}
	if d.RadioSummary != nil {
		if detail.Model == "" {
			detail.Model = d.RadioSummary.Model
		}
		if detail.Version == "" {
			detail.Version = d.RadioSummary.Version
		}
		if detail.Uptime == "" {
			detail.Uptime = d.RadioSummary.Uptime
		}
		if d.RadioSummary.CPU != nil {
			detail.CPU = d.RadioSummary.CPU
		}
		if d.RadioSummary.Clients != nil {
			detail.Counts["ap_clients"] = *d.RadioSummary.Clients
		}
	}
	if d.Live != nil && d.Live.CPU != nil {
		detail.CPU = d.Live.CPU
	}
}

func (c *InspectClient) populateDevicePPPoECounts(
	ctx context.Context, d equipment.Device, detail *InspectDeviceDetail, raw bool,
) {
	if d.PPPoE != nil {
		detail.Counts["sessions_online"] = d.PPPoE.Online
		detail.Counts["sessions_offline"] = d.PPPoE.Offline
		detail.Counts["sessions"] = d.PPPoE.Online + d.PPPoE.Offline
	}
	r := c.authCall(ctx, Request{Op: "pppoe.summary", PPPoE: &equipment.PPInput{DeviceID: d.ID}})
	if r.Code == foundation.OK && r.Data != nil && r.Data.PPPoE != nil && r.Data.PPPoE.Summary != nil {
		sm := r.Data.PPPoE.Summary
		detail.Counts["sessions_online"] = sm.Online
		detail.Counts["sessions_offline"] = sm.Offline
		detail.Counts["sessions"] = sm.Online + sm.Offline
		detail.Counts["pppoe_servers"] = sm.Servers
		detail.Counts["pppoe_plans"] = sm.Plans
		detail.Counts["drops_today"] = sm.DropsToday
	}
	for _, screen := range []string{"secrets", "profiles"} {
		lr := c.authCall(ctx, Request{
			Op: "pppoe.ppp-list",
			PPPoE: &equipment.PPInput{
				DeviceID: d.ID, PPPQuery: &equipment.PPPQuery{Screen: screen, PageSize: 25},
			},
		})
		if lr.Code == foundation.OK && lr.Data != nil && lr.Data.PPPoE != nil {
			detail.Counts["pppoe_"+screen] = lr.Data.PPPoE.Total
		}
	}
	c.populateDeviceCurrentPPPoE(ctx, d.ID, detail, raw)
}

func (c *InspectClient) populateDeviceCurrentPPPoE(
	ctx context.Context, deviceID string, detail *InspectDeviceDetail, raw bool,
) {
	cur := c.authCall(ctx, Request{
		Op: "pppoe.current",
		PPPoE: &equipment.PPInput{
			DeviceID: deviceID, Query: &equipment.PPQuery{Sort: "login"},
		},
	})
	if cur.Code != foundation.OK || cur.Data == nil || cur.Data.PPPoE == nil {
		return
	}
	pp := cur.Data.PPPoE
	if pp.Attempt != nil && pp.Attempt.State == "FAILED" && detail.LastError == "" {
		detail.LastError = string(pp.Attempt.Code)
		detail.LastErrorReason = pp.Attempt.Quality.Reason
		if detail.LastErrorReason == "" {
			detail.LastErrorReason = detail.LastError
		}
		detail.LastErrorAt = pp.Attempt.At
	}
	for i, row := range pp.Rows {
		if raw {
			detail.RawSessions = append(detail.RawSessions, fmt.Sprintf("%s (%s %s)", row.Login, row.Address, row.Caller))
		} else {
			detail.MaskedClients = append(detail.MaskedClients, fmt.Sprintf("cliente%02d", i+1))
		}
	}
}

func (c *InspectClient) populateDeviceRadioCounts(
	ctx context.Context, d equipment.Device, detail *InspectDeviceDetail, raw bool,
) {
	r := c.authCall(ctx, Request{Op: "radio.current", Radio: &equipment.RadioInput{DeviceID: d.ID}})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Radio == nil || r.Data.Radio.Reading == nil {
		return
	}
	rv := r.Data.Radio
	detail.Counts["ap_clients"] = rv.Total
	detail.Counts["radio_interfaces"] = len(rv.Reading.Interfaces)
	for i, cl := range rv.Reading.Clients {
		if raw {
			detail.RawClients = append(detail.RawClients, fmt.Sprintf("%s (%s %s)", cl.Name, cl.MAC, cl.Login))
		} else if len(detail.MaskedClients) < rv.Total {
			detail.MaskedClients = append(detail.MaskedClients, fmt.Sprintf("cliente%02d", i+1))
		}
	}
}

func (c *InspectClient) populateDeviceConfigCounts(ctx context.Context, deviceID string, detail *InspectDeviceDetail) {
	in := inspectConfigInput(deviceID)
	r := c.authCall(ctx, Request{
		Op: "config.list", Config: &in,
	})
	if r.Code == foundation.OK && r.Data != nil && r.Data.Config != nil {
		detail.Counts["config_versions"] = len(r.Data.Config.Versions)
	}
}

func (c *InspectClient) Events(
	ctx context.Context, target string, since time.Duration, kind string, raw bool,
) ([]InspectEvent, foundation.Code) {
	// ignored: groups and error maps are not used when resolving a device for events.
	devs, _, _, code := c.listRawDevices(ctx)
	if code != foundation.OK {
		return nil, code
	}
	// ignored: CPE ordinal is not needed for events output.
	d, _, ok := resolveInspectTargetDevice(devs, target)
	if !ok {
		return nil, foundation.Invalid
	}
	if since <= 0 {
		since = 24 * time.Hour
	}
	r := c.authCall(ctx, Request{
		Op: "inspect.events",
		Inspect: &InspectInput{
			DeviceID:     d.ID,
			SinceSeconds: int64(since / time.Second),
			Kind:         kind,
		},
	})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Inspect == nil {
		return nil, r.Code
	}
	events := r.Data.Inspect.Events
	if !raw {
		maskInspectEventLogins(events)
	}
	return events, foundation.OK
}

func maskInspectEventLogins(events []InspectEvent) {
	aliases := map[string]string{}
	n := 0
	for i := range events {
		login := events[i].Login
		if login == "" {
			continue
		}
		alias, exists := aliases[login]
		if !exists {
			n++
			alias = fmt.Sprintf("cliente%02d", n)
			aliases[login] = alias
		}
		events[i].Login = alias
	}
}
