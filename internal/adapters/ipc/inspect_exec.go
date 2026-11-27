package ipc

import (
	"context"
	"log"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/terminal"
)

const inspectCommandBlocked equipment.Code = "BLOCKED"

func (s *Server) runInspectOperation(ctx context.Context, uid uint32, q Request, scope access.Command,
	hooks InspectHooks, accepted time.Time,
) routerssh.ProbeResult {
	if q.Op != "inspect.exec-start" {
		return s.probeTarget(ctx, uid, q.Inspect, scope, hooks)
	}
	ctx, cancel := context.WithDeadline(ctx, accepted.Add(10*time.Second))
	defer cancel()
	result := routerssh.ProbeResult{Code: equipment.RadioCodeDeadlineExceeded}
	if ctx.Err() == nil {
		result = s.inspectReadOnlyCommand(ctx, uid, q.Inspect, scope, hooks)
	}
	log.Printf("inspect exec uid=%d device=%s code=%s bytes=%d", uid, q.Inspect.DeviceID, result.Code, result.Bytes)
	return result
}

func (s *Server) inspectReadOnlyCommand(ctx context.Context, uid uint32, in *InspectInput, scope access.Command,
	hooks InspectHooks,
) routerssh.ProbeResult {
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return routerssh.ProbeResult{Code: equipment.Code(code)}
	}
	// Evaluate the raw bytes before normalizing whitespace or opening the vault.
	t, code := hooks.ProbeStore.ReadPPTarget(ctx, scope.Profile, in.DeviceID, false)
	if code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	dialect := routerssh.TerminalDialect(t.Device)
	if !terminal.AgentAllowed(dialect, in.Command) {
		return routerssh.ProbeResult{Code: inspectCommandBlocked}
	}
	check := func() equipment.Code {
		if auth := s.authorizeInspect(ctx, uid, scope); auth != foundation.OK {
			return equipment.Code(auth)
		}
		current, code := hooks.ProbeStore.ReadPPTarget(ctx, scope.Profile, in.DeviceID, false)
		if code == equipment.OK && (!sameProbeTarget(t, current) || routerssh.TerminalDialect(current.Device) != dialect) {
			return equipment.Revision
		}
		return code
	}
	return executeInspectAuthorized(ctx, hooks, t, strings.Join(strings.Fields(in.Command), " "), check)
}

func executeInspectAuthorized(ctx context.Context, hooks InspectHooks, t equipment.PPTarget, command string,
	check func() equipment.Code,
) routerssh.ProbeResult {
	if code := validateProbeTarget(t); code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	target, code := hooks.ProbeStore.ReadPPTarget(ctx, t.Company, t.Device.ID, true)
	if code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	if !sameProbeTarget(t, target) {
		return routerssh.ProbeResult{Code: equipment.Revision}
	}
	meta := target.Credential.Metadata
	secret, code := hooks.ProbeVault.Open(target.Installation, target.Company, meta.ID, meta.Revision,
		target.Credential.Envelope, target.Wrapped)
	if code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	result := hooks.Registry.RunAgentRead(ctx, target, secret, command, check)
	secret = ""
	if ctx.Err() == nil {
		if code = check(); code != equipment.OK {
			return routerssh.ProbeResult{Code: code}
		}
	}
	return result
}

func (c *InspectClient) Exec(ctx context.Context, target, command string) (InspectProbeReport, foundation.Code) {
	in, code := c.inspectDiagnosticTarget(ctx, target)
	if code != foundation.OK {
		return InspectProbeReport{}, code
	}
	in.Command = command
	view, code := c.inspectDiagnosticCall(ctx, "inspect.exec-start", in)
	if code != foundation.OK {
		return InspectProbeReport{}, code
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return c.pollInspectProbe(ctx, view.ProbeJobID)
}
