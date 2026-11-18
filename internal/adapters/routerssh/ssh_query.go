package routerssh

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"net"
	"strconv"
	"strings"
	"time"
)

func (a Adapter) Query(
	ctx context.Context,
	d equipment.Device,
	user, secret string,
	check func() equipment.Code,
) (*equipment.Observation, equipment.Code) {
	if a.Registry != nil {
		return a.queryPooled(ctx, d, user, secret, check)
	}
	if c := check(); c != equipment.OK {
		return nil, c
	}
	conn, done, c := dial(ctx, d)
	if c != equipment.OK {
		return nil, c
	}
	defer done()
	client, c := openQuerySSHClient(ctx, conn, d, user, secret, check)
	secret = ""
	if c != equipment.OK {
		return nil, c
	}
	defer client.Close()
	budget := &outputBudget{conn: conn}
	run := func(command string) (string, equipment.Code) {
		return runQuerySession(ctx, client, budget, command, check)
	}
	o, c := readQuerySummary(d, run)
	if c != equipment.OK {
		return nil, c
	}
	readQueryInterfaces(ctx, conn, o, run)
	return o, equipment.OK
}

func (a Adapter) queryPooled(
	ctx context.Context, d equipment.Device, user, secret string, check func() equipment.Code,
) (*equipment.Observation, equipment.Code) {
	defer func() { secret = "" }()
	mc, reused, code := a.Registry.acquire(ctx, d, user, secret, check, equipment.QueryBudget)
	if code != equipment.OK {
		return nil, code
	}
	budget := &outputBudget{}
	retrySecret := secret
	secret = ""
	defer func() { retrySecret = "" }()
	run := func(rctx context.Context, cmd string) (string, equipment.Code) {
		if c := check(); c != equipment.OK {
			return "", c
		}
		text, errText, openCode, e := runOnManagedConn(rctx, mc, cmd, budget)
		if (openCode == equipment.RadioCodeSSHConnectionLost || isTransportDropError(mc, e)) && reused {
			reused = false
			s := retrySecret
			retrySecret = ""
			next, rc := a.Registry.reopen(rctx, d, mc, user, s, check)
			if rc != equipment.OK {
				return "", rc
			}
			mc = next
			text, errText, openCode, e = runOnManagedConn(rctx, mc, cmd, budget)
		}
		if openCode != equipment.OK {
			return "", openCode
		}
		return classifyQueryOutput(rctx, budget, e, text, errText)
	}
	o, c := readQuerySummary(d, func(cmd string) (string, equipment.Code) { return run(ctx, cmd) })
	if c != equipment.OK {
		return nil, c
	}
	ifaceCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	readQueryInterfaces(ifaceCtx, nil, o, func(cmd string) (string, equipment.Code) { return run(ifaceCtx, cmd) })
	return o, equipment.OK
}

func openQuerySSHClient(
	ctx context.Context,
	conn net.Conn,
	d equipment.Device,
	user, secret string,
	check func() equipment.Code,
) (*ssh.Client, equipment.Code) {
	cfg := config(user)
	mismatch := false
	hostSeen := false
	cfg.HostKeyCallback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
		hostSeen = true
		if ssh.FingerprintSHA256(key) != d.Fingerprint {
			mismatch = true
			return errors.New("host key mismatch")
		}
		if c := check(); c != equipment.OK {
			return errors.New("authorization changed")
		}
		return nil
	}
	cfg.Auth = []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
		if c := check(); c != equipment.OK {
			return "", errors.New("authorization changed")
		}
		return secret, nil
	})}
	endpoint := net.JoinHostPort(d.Address, strconv.Itoa(d.Port))
	cc, channels, requests, e := ssh.NewClientConn(conn, endpoint, cfg)
	secret = ""
	if e != nil {
		return nil, classifySSHConnectError(ctx, e, mismatch, hostSeen)
	}
	return ssh.NewClient(cc, channels, requests), equipment.OK
}

func classifySSHConnectError(
	ctx context.Context, e error, mismatch, hostSeen bool,
) equipment.Code {
	if mismatch {
		return equipment.TrustChanged
	}
	if timedOut(ctx, e) {
		return equipment.RadioCodeDeadlineExceeded
	}
	if strings.Contains(e.Error(), "unable to authenticate, attempted methods") {
		return equipment.RadioCodeRemoteAuthFailed
	}
	if !hostSeen ||
		strings.Contains(e.Error(), "no common algorithm") ||
		strings.Contains(e.Error(), "no common") {
		return equipment.RadioCodeSSHNegotiationFailed
	}
	return equipment.RadioCodeSSHConnectionLost
}

func runQuerySession(
	ctx context.Context,
	client *ssh.Client,
	budget *outputBudget,
	command string,
	check func() equipment.Code,
) (string, equipment.Code) {
	if c := check(); c != equipment.OK {
		return "", c
	}
	session, e := client.NewSession()
	if e != nil {
		var denied *ssh.OpenChannelError
		if errors.As(e, &denied) && denied.Reason == ssh.Prohibited {
			return "", equipment.RadioCodeRemotePermissionDenied
		}
		return "", equipment.RadioCodeSSHConnectionLost
	}
	defer session.Close()
	out, stderr := &limitedOutput{budget: budget}, &limitedOutput{budget: budget}
	session.Stdout = out
	session.Stderr = stderr
	e = session.Run(command)
	text, errText := out.buf.String(), stderr.buf.String()
	return classifyQueryOutput(ctx, budget, e, text, errText)
}

func classifyQueryOutput(
	ctx context.Context, budget *outputBudget, e error, text, errText string,
) (string, equipment.Code) {
	if budget.overflowed() {
		return "", equipment.Limit
	}
	if timedOut(ctx, e) {
		return "", equipment.RadioCodeDeadlineExceeded
	}
	if permissionDiagnostic(text) || permissionDiagnostic(errText) {
		return "", equipment.RadioCodeRemotePermissionDenied
	}
	if e != nil || len(errText) != 0 {
		return "", equipment.Partial
	}
	return text, equipment.OK
}

func readQuerySummary(
	d equipment.Device, run func(string) (string, equipment.Code),
) (*equipment.Observation, equipment.Code) {
	identity, c := run(deviceparse.IdentityCommand)
	if c != equipment.OK {
		return nil, c
	}
	if !strings.HasPrefix(identity, "identity=") {
		return nil, equipment.Partial
	}
	identity = strings.TrimPrefix(identity, "identity=")
	resource, c := run(deviceparse.ResourceCommand)
	if c != equipment.OK {
		return nil, c
	}
	o, c := deviceparse.ParseSummary(identity, resource)
	if c != equipment.OK {
		return nil, c
	}
	o.At = time.Now().UTC().Format(time.RFC3339Nano)
	o.Source = fmt.Sprintf("SSH · %s:%d · %s", d.Address, d.Port, d.Fingerprint)
	o.Quality = "complete"
	return o, equipment.OK
}

func readQueryInterfaces(
	ctx context.Context,
	conn net.Conn,
	o *equipment.Observation,
	run func(string) (string, equipment.Code),
) {
	if conn != nil {
		deadline := time.Now().Add(6 * time.Second)
		if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
			deadline = end
		}
		// ignored: best-effort socket deadline on standalone query connection.
		_ = conn.SetDeadline(deadline)
	}
	interfaces, code := run(deviceparse.InterfacesCommand)
	if code == equipment.OK {
		code = deviceparse.ParseInterfaces(o, interfaces)
	}
	if code != equipment.OK {
		o.Interfaces = nil
		o.InterfacePart = &equipment.InterfacePart{Status: "failed", Code: code}
		o.Quality = "partial"
		return
	}
	o.InterfacePart.At = time.Now().UTC().Format(time.RFC3339Nano)
	o.InterfacePart.Source = o.Source
	if o.InterfacePart.Status != "complete" {
		o.Quality = "partial"
	}
}
