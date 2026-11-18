package routerssh

import (
	"bufio"
	"context"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"strings"
)

// stream owns exactly one SSH channel. Cancellation closes it even when the
// remote peer stops producing output; no goroutine is left waiting on Scanner.
func (r *ppCommandRunner) stream(command string, consume func(string) equipment.Code) equipment.Code {
	if code := r.check(); code != equipment.OK {
		return code
	}
	session, release, code := r.openStreamSession()
	if code != equipment.OK {
		return code
	}
	defer release()
	stop := context.AfterFunc(r.ctx, func() { session.Close() })
	defer stop()
	output, err := session.StdoutPipe()
	if err != nil {
		return equipment.RadioCodeSSHConnectionLost
	}
	stderr := &limitedOutput{budget: r.budget, onOverflow: func() {
		// ignored: overflow closes only this streaming channel.
		_ = session.Close()
	}}
	session.Stderr = stderr
	r.countCommand()
	if err = session.Start(command); err != nil {
		return equipment.RadioCodeSSHConnectionLost
	}
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 1024), 1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if code := r.checkStreamLine(line); code != equipment.OK {
			return code
		}
		if code := consume(line); code != equipment.OK {
			return code
		}
	}
	if scanner.Err() != nil {
		return equipment.Partial
	}
	return r.finishStream(session.Wait(), stderr)
}

func (r *ppCommandRunner) finishStream(waitErr error, stderr *limitedOutput) equipment.Code {
	if r.ctx.Err() != nil {
		return contextErrorCode(r.ctx)
	}
	if r.budget.overflowed() {
		return equipment.Limit
	}
	if permissionDiagnostic(stderr.buf.String()) {
		return equipment.RadioCodeRemotePermissionDenied
	}
	if routeros.CollectorSyntaxDiagnostic(stderr.buf.String()) {
		return equipment.CollectorDefect
	}
	if waitErr != nil || stderr.buf.Len() != 0 {
		return equipment.RadioCodeSSHConnectionLost
	}
	return equipment.OK
}

func (r *ppCommandRunner) openStreamSession() (*ssh.Session, func(), equipment.Code) {
	if r.mc != nil {
		session, release, code := r.mc.openSession(r.ctx)
		if code == equipment.RadioCodeSSHConnectionLost && r.reused && r.reopen != nil {
			r.reused = false
			next, rc := r.reopen(r.ctx)
			if rc != equipment.OK {
				return nil, nil, rc
			}
			r.mc = next
			session, release, code = r.mc.openSession(r.ctx)
		}
		return session, release, code
	}
	session, code := openPPCommandSession(r.client)
	if code != equipment.OK {
		return nil, nil, code
	}
	return session, func() {
		// ignored: stream cleanup closes only this SSH channel.
		_ = session.Close()
	}, equipment.OK
}

func (r *ppCommandRunner) checkStreamLine(line string) equipment.Code {
	measured := &limitedOutput{budget: r.budget}
	// ignored: only the bounded writer error is needed; no transcript copy retained.
	if _, err := measured.Write([]byte(line + "\n")); err != nil {
		return equipment.Limit
	}
	if permissionDiagnostic(line) {
		return equipment.RadioCodeRemotePermissionDenied
	}
	if routeros.CollectorSyntaxDiagnostic(line) {
		return equipment.CollectorDefect
	}
	return equipment.OK
}
