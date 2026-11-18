package routerssh

import (
	"context"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"strings"
	"time"
)

type radioOpenTarget struct {
	device equipment.Device
	user   string
	secret string
	family equipment.RadioFamily
	link   *equipment.RadioLink
	check  func() equipment.Code
	probe  bool
}

func (a Adapter) openRadioTarget(ctx context.Context, target radioOpenTarget) (*radioSession, equipment.Code) {
	defer func() { target.secret = "" }()
	if !admitsRadioSession(target.device.Role, target.family, target.link) {
		return nil, equipment.Invalid
	}
	if a.Registry != nil {
		return a.openPooledRadioSession(ctx, target)
	}
	return openRadioSession(ctx, target.device, target.user, target.secret, target.family, target.link, target.check, target.probe)
}

func (a Adapter) openPooledRadioSession(ctx context.Context, target radioOpenTarget) (*radioSession, equipment.Code) {
	defer func() { target.secret = "" }()
	// ignored: pooled radio session keeps no separate reused flag.
	mc, _, c := a.Registry.acquire(ctx, target.device, target.user, target.secret, target.check, equipment.QueryBudget)
	target.secret = ""
	if c != equipment.OK {
		return nil, c
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	r := &radioSession{
		ctx: ctx, cancel: cancel, reg: a.Registry, mc: mc, check: target.check,
		d: target.device, family: target.family, link: target.link, serverVersion: mc.serverVersion,
		legacy: mc.legacy, negotiated: mc.negotiated,
	}
	if target.device.Role == equipment.RoleAP && target.probe {
		r.startProbe()
	}
	return r, equipment.OK
}

func (r *radioSession) runPooled(command string) (string, float64, equipment.Code) {
	started := time.Now()
	cmdCtx, cancel := context.WithTimeout(r.ctx, 3*time.Second)
	defer cancel()
	budget := &outputBudget{limit: equipment.PPWireBytes}
	outText, errText, openCode, e := runOnManagedConn(cmdCtx, r.mc, command, budget)
	seconds := time.Since(started).Seconds()
	if openCode != equipment.OK {
		r.Close()
		return "", seconds, openCode
	}
	return r.classifyRadioOutput(outText, errText, e, budget.overflowed(), seconds)
}

func (r *radioSession) classifyRadioOutput(
	outText, errText string, e error, overflow bool, seconds float64,
) (string, float64, equipment.Code) {
	if c := r.check(); c != equipment.OK {
		r.Close()
		return "", seconds, c
	}
	if r.ctx.Err() != nil {
		r.Close()
		return "", seconds, equipment.Cancelled
	}
	if overflow {
		r.Close()
		return "", seconds, equipment.Limit
	}
	if routeros.CollectorSyntaxDiagnostic(outText) || routeros.CollectorSyntaxDiagnostic(errText) {
		r.Close()
		return "", seconds, equipment.CollectorDefect
	}
	if permissionDiagnostic(outText) || permissionDiagnostic(errText) {
		r.Close()
		return "", seconds, equipment.RadioCodeRemotePermissionDenied
	}
	recordRadioGoldenOutput(r.d.ID, outText)
	if e != nil || len(errText) != 0 {
		reason := "exit"
		if len(errText) != 0 {
			reason = "stderr"
		}
		r.failure = &equipment.RadioFailure{Reason: reason, Bytes: len(outText) + len(errText)}
		r.Close()
		if seconds >= 3 {
			return "", seconds, equipment.RadioCodeDeadlineExceeded
		}
		return "", seconds, equipment.Partial
	}
	return outText, seconds, equipment.OK
}

// Classification observes the error before the caller closes its context.
// This helper neither authenticates nor changes the connection or credentials.
func radioHandshakeResult(ctx context.Context, err error, authCode equipment.Code, mismatch, seen bool) equipment.Code {
	switch {
	case authCode != equipment.OK:
		return authCode
	case mismatch:
		return equipment.TrustChanged
	case ctx.Err() == context.Canceled:
		return equipment.Cancelled
	case timedOut(ctx, err):
		return equipment.RadioCodeDeadlineExceeded
	case strings.Contains(err.Error(), "unable to authenticate"):
		return equipment.RadioCodeRemoteAuthFailed
	case !seen:
		return equipment.RadioCodeSSHNegotiationFailed
	default:
		return equipment.RadioCodeSSHConnectionLost
	}
}

func (r *radioSession) recordNegotiatedConnection(conn ssh.Conn) {
	r.legacy = legacyNegotiated(conn)
	if algorithms, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
		selected := algorithms.Algorithms()
		r.negotiated = []string{selected.KeyExchange, selected.HostKey}
	}
}

func (r *radioSession) startProbe() {
	r.probeReady = make(chan struct{}, 1)
	r.probeExited = make(chan struct{})
	go r.probeLoop()
}
