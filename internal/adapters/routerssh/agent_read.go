package routerssh

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/terminal"
)

func TerminalDialect(d equipment.Device) terminal.Dialect {
	if d.RadioSummary != nil {
		switch d.RadioSummary.Family {
		case equipment.RadioAirOSV6, equipment.RadioIntelbrasWOM:
			return terminal.Shell
		case equipment.RadioRouterOSWirelessV6:
			return terminal.RouterOS
		}
	}
	if d.Result != nil {
		switch d.Result.Family {
		case equipment.RouterFamilyV6, equipment.RouterFamilyV7:
			return terminal.RouterOS
		case string(equipment.RadioAirOSV6), string(equipment.RadioIntelbrasWOM):
			return terminal.Shell
		}
	}
	return 0
}

func (r *Registry) RunAgentRead(ctx context.Context, target equipment.PPTarget, secret, command string,
	check func() equipment.Code,
) (result ProbeResult) {
	started := time.Now()
	defer func() { result.TotalMS = time.Since(started).Milliseconds() }()
	entry := r.entryFor(registryDeviceKey(target.Device))
	if entry == nil {
		return ProbeResult{Code: equipment.Unavailable}
	}
	release, code := entry.reserveInspectProbe(ctx)
	if code != equipment.OK {
		return ProbeResult{Code: code}
	}
	defer release()
	// ignored: fresh and reused connections obey the same managed read limits.
	conn, _, code := r.acquire(ctx, target.Device, target.Credential.Metadata.User, secret, check, 10*time.Second)
	secret = ""
	if code != equipment.OK {
		return ProbeResult{Code: code, Reason: InspectReasonConnect}
	}
	if code = check(); code != equipment.OK {
		return ProbeResult{Code: code}
	}
	return runAgentRead(ctx, conn, command)
}

func runAgentRead(ctx context.Context, conn *managedConn, command string) ProbeResult {
	const limit = 64 * 1024
	budget := &outputBudget{limit: limit}
	commandStart := time.Now()
	out, stderr, code, err := runOnManagedConn(ctx, conn, command, budget)
	budget.mu.Lock()
	size, overflow := budget.n, budget.overflow
	budget.mu.Unlock()
	result := ProbeResult{Code: inspectCommandCode(out, stderr, code, err, overflow), Bytes: size,
		CommandMS: time.Since(commandStart).Milliseconds()}
	if result.Code == equipment.OK {
		result.Text = safeAgentRead(command, terminal.MaskOutput(out))
		if len(result.Text) > limit {
			return ProbeResult{Code: equipment.Limit}
		}
	}
	return result
}

var numericDiagnostic = regexp.MustCompile(`^(?:[A-Za-z_()]+: +)?[0-9][0-9 ,.:%+a-zA-Z]*$`)
var uptimeDiagnostic = regexp.MustCompile(`^ *[0-9:]+ up [0-9:, a-z]+,  load average: [0-9., ]+$`)

func safeAgentRead(command, out string) string {
	if command == terminal.RouterOSChangeCount || command == terminal.RouterOSHistoryCount {
		count := strings.TrimSpace(out)
		// ignored: only a validated decimal string may leave the diagnostic reader.
		if _, err := strconv.ParseUint(count, 10, 32); err == nil {
			return count
		}
		return ""
	}
	if command == "uptime" || strings.HasPrefix(command, "cat /proc/") {
		var safe []string
		for _, line := range strings.Split(out, "\n") {
			if numericDiagnostic.MatchString(line) || uptimeDiagnostic.MatchString(line) {
				safe = append(safe, line)
			}
		}
		return strings.Join(safe, "\n")
	}
	switch command {
	case "wstalist":
		return radioparse.AnonymizeInspectProbe("wstalist", out)
	case "mca-status":
		return radioparse.AnonymizeInspectProbe("status", out)
	case "/system health print":
		return radioparse.AnonymizeInspectProbe("health", out)
	}
	return radioparse.AnonymizeInspectProbe("", out)
}
