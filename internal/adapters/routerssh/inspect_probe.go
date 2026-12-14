package routerssh

import (
	"context"
	"slices"
	"time"

	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
)

var inspectCommands = map[string]string{
	"resource":     "/system resource print",
	"health":       "/system health print",
	"radius-flags": "/radius print without-paging",
	"identity":     "/system identity print",
	"registration": "/interface wireless registration-table print stats detail without-paging",
	"wireless":     "/interface wireless print detail without-paging",
	"wireless-monitor": `:foreach w in=[/interface wireless find] do={` +
		`:put ("L07-INTERFACE=" . [/interface wireless get $w name]); /interface wireless monitor $w once}`,
	// L-RADIO-CFG sonda: read-only projections of the AP configuration fields.
	"wireless-advanced": "/interface wireless print advanced detail without-paging",
	"wireless-config":   radioConfigProbe,
	// Security profiles are read field by field: never print the menu, which shows the keys.
	"wireless-security": radioSecurityProbe,
	"interfaces":        "/interface print detail without-paging",
	"ppp-active":        "/ppp active print detail without-paging",
	"pppoe-server":      "/interface pppoe-server server print detail without-paging",
	"ap-complete":       radioparse.RadioAPCommand,
	"status":            radioparse.RadioAirOSCommand,
	"wstalist":          "wstalist",
	"wom":               radioparse.RadioWOMCommand,
}

const radioConfigProbe = `:foreach w in=[/interface wireless find] do={:do {:put ("L07-CFG name=\"" . ` +
	`[/interface wireless get $w name] . "\" country=\"" . [/interface wireless get $w country] . ` +
	`"\" distance=\"" . [/interface wireless get $w distance] . "\" max-station-count=\"" . ` +
	`[/interface wireless get $w max-station-count] . "\" antenna-gain=\"" . [/interface wireless get $w antenna-gain] . ` +
	`"\" security-profile=\"" . [/interface wireless get $w security-profile] . "\" wds-mode=\"" . ` +
	`[/interface wireless get $w wds-mode] . "\"")} on-error={:put ("L07-CFG name=\"" . ` +
	`[/interface wireless get $w name] . "\" error=\"yes\"")}}`

const radioSecurityProbe = `:foreach p in=[/interface wireless security-profiles find] do={:put ("L07-SEC name=\"" . ` +
	`[/interface wireless security-profiles get $p name] . "\" mode=\"" . ` +
	`[/interface wireless security-profiles get $p mode] . "\" authentication-types=\"" . ` +
	`[/interface wireless security-profiles get $p authentication-types] . "\"")}`

func InspectProbeNames() []string {
	names := make([]string, 0, len(inspectCommands)+len(inspectInventoryCommands))
	for name := range inspectCommands {
		names = append(names, name)
	}
	for name := range inspectInventoryCommands {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func IsInspectProbe(name string) bool {
	// ignored: sampling mode is only needed by the runner.
	command, _ := inspectCommand(name)
	return command != ""
}

const InspectReasonConnect = "ssh-connect"

type ProbeResult struct {
	Code        equipment.Code `json:"code"`
	TotalMS     int64          `json:"total_ms"`
	CommandMS   int64          `json:"command_ms"`
	Reason      string         `json:"reason,omitempty"`
	FirstByteMS *int64         `json:"first_byte_ms"`
	CPUBefore   *int           `json:"cpu_before,omitempty"`
	CPUDuring   *int           `json:"cpu_during,omitempty"`
	Bytes       int            `json:"bytes"`
	Text        string         `json:"text,omitempty"`
}

func (r *Registry) InspectProbe(ctx context.Context, target equipment.PPTarget, secret, name string,
	check func() equipment.Code,
) (result ProbeResult) {
	started := time.Now()
	defer func() { result.TotalMS = time.Since(started).Milliseconds() }()
	command, inventory := inspectCommand(name)
	if command == "" {
		return ProbeResult{Code: equipment.Invalid}
	}
	d := target.Device
	e := r.entryFor(registryDeviceKey(d))
	if e == nil {
		return ProbeResult{Code: equipment.Unavailable}
	}
	release, code := e.reserveInspectProbe(ctx)
	if code != equipment.OK {
		return ProbeResult{Code: code}
	}
	defer release()
	// ignored: reused and new connections use the same channel queue.
	mc, _, code := r.acquire(ctx, d, target.Credential.Metadata.User, secret, check, equipment.QueryBudget)
	secret = ""
	if code != equipment.OK {
		return ProbeResult{Code: code, Reason: InspectReasonConnect}
	}
	if code = check(); code != equipment.OK {
		return ProbeResult{Code: code}
	}
	if inventory {
		return runInventoryProbe(ctx, mc, name, command, started)
	}
	return runInspectProbe(ctx, mc, name, command, started)
}

func (e *deviceConnEntry) reserveInspectProbe(ctx context.Context) (func(), equipment.Code) {
	select {
	case e.inspectSem <- struct{}{}:
	case <-ctx.Done():
		return nil, contextErrorCode(ctx)
	}
	timer := time.NewTimer(max(0, time.Until(e.nextInspect)))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		<-e.inspectSem
		return nil, contextErrorCode(ctx)
	case <-timer.C:
		return func() {
			e.nextInspect = time.Now().Add(2 * time.Second)
			<-e.inspectSem
		}, equipment.OK
	}
}

func runInspectProbe(ctx context.Context, mc *managedConn, name, command string, started time.Time) ProbeResult {
	cmdCtx, cancel := context.WithTimeout(ctx, inspectProbeTimeout(name))
	defer cancel()
	budget := &outputBudget{limit: equipment.PPWireBytes, measureFirst: true}
	commandStart := time.Now()
	out, stderr, code, err := runOnManagedConn(cmdCtx, mc, command, budget)
	budget.mu.Lock()
	first, size, overflow := budget.firstByte, budget.n, budget.overflow
	budget.mu.Unlock()
	result := ProbeResult{Bytes: size, CommandMS: time.Since(commandStart).Milliseconds(),
		Code: inspectCommandCode(out, stderr, code, err, overflow)}
	if !first.IsZero() {
		ms := first.Sub(started).Milliseconds()
		result.FirstByteMS = &ms
	}
	if result.Code == equipment.OK && name == "ap-complete" {
		reading, parsed := radioparse.ParseRadioAP(out)
		result.Code = parsed
		if reading != nil && reading.Failure != nil {
			result.Reason = reading.Failure.Reason
		}
	}
	if canInspectProbeText(result.Code) {
		if inspectInventoryCommands[name] != "" {
			result.Text = radioparse.AnonymizeInventoryProbe(out, name)
		} else {
			result.Text = radioparse.AnonymizeInspectProbe(name, out)
		}
	}
	return result
}

func inspectProbeTimeout(name string) time.Duration {
	if name == "cpu-profile" {
		return 9 * time.Second
	}
	return 3 * time.Second
}

func inspectCommandCode(out, stderr string, code equipment.Code, err error, overflow bool) equipment.Code {
	switch {
	case overflow:
		return equipment.Limit
	case code != equipment.OK:
		return code
	case routeros.CollectorSyntaxDiagnostic(out) || routeros.CollectorSyntaxDiagnostic(stderr):
		return equipment.CollectorDefect
	case permissionDiagnostic(out) || permissionDiagnostic(stderr):
		return equipment.RadioCodeRemotePermissionDenied
	case err != nil || stderr != "":
		return equipment.Partial
	default:
		return equipment.OK
	}
}

func canInspectProbeText(code equipment.Code) bool {
	return code == equipment.OK || code == equipment.Partial || code == equipment.RadioCodeDeadlineExceeded
}
