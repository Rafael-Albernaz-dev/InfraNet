package routerssh

import (
	"context"
	"errors"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"log"
	"strings"
)

type ppCommandRunner struct {
	ctx      context.Context
	client   *ssh.Client
	mc       *managedConn
	reused   bool
	reopen   func(context.Context) (*managedConn, equipment.Code)
	budget   *outputBudget
	check    func() equipment.Code
	commands *int
}

func (r *ppCommandRunner) run(command string) (string, equipment.Code) {
	return r.runWithContext(r.ctx, command)
}

func (r *ppCommandRunner) runWithContext(ctx context.Context, command string) (string, equipment.Code) {
	if c := r.check(); c != equipment.OK {
		return "", c
	}
	if r.mc != nil {
		return r.runManaged(ctx, command)
	}
	session, code := openPPCommandSession(r.client)
	if code != equipment.OK {
		return "", code
	}
	defer session.Close()
	stop := context.AfterFunc(ctx, func() {
		// ignored: sub-context cancellation closes only this direct SSH session.
		_ = session.Close()
		// ignored: sub-context cancellation closes only this direct SSH transport.
		_ = r.client.Close()
	})
	defer stop()
	out, stderr := &limitedOutput{budget: r.budget}, &limitedOutput{budget: r.budget}
	session.Stdout = out
	session.Stderr = stderr
	r.countCommand()
	e := session.Run(command)
	logPPPingExecution(command, e, out.buf.String(), stderr.buf.String())
	return r.classifyCommandResult(ctx, e, out.buf.String(), stderr.buf.String())
}

func (r *ppCommandRunner) runManaged(ctx context.Context, command string) (string, equipment.Code) {
	r.countCommand()
	text, errText, openCode, e := runOnManagedConn(ctx, r.mc, command, r.budget)
	if (openCode == equipment.RadioCodeSSHConnectionLost || isTransportDropError(r.mc, e)) &&
		r.reused && r.reopen != nil {
		r.reused = false
		next, rc := r.reopen(ctx)
		if rc != equipment.OK {
			return "", rc
		}
		r.mc = next
		text, errText, openCode, e = runOnManagedConn(ctx, r.mc, command, r.budget)
	}
	if openCode != equipment.OK {
		return "", openCode
	}
	logPPPingExecution(command, e, text, errText)
	return r.classifyCommandResult(ctx, e, text, errText)
}

func (r *ppCommandRunner) countCommand() {
	r.budget.mu.Lock()
	(*r.commands)++
	r.budget.mu.Unlock()
}

func (r *ppCommandRunner) classifyCommandResult(
	ctx context.Context, e error, text, errText string,
) (string, equipment.Code) {
	if r.budget.overflowed() {
		return "", equipment.Limit
	}
	if timedOut(ctx, e) {
		return "", equipment.RadioCodeDeadlineExceeded
	}
	if routeros.CollectorSyntaxDiagnostic(text) || routeros.CollectorSyntaxDiagnostic(errText) {
		return "", equipment.CollectorDefect
	}
	if permissionDiagnostic(text) || permissionDiagnostic(errText) {
		return "", equipment.RadioCodeRemotePermissionDenied
	}
	if e != nil || len(errText) != 0 {
		return "", equipment.Partial
	}
	return text, equipment.OK
}

func openPPCommandSession(client *ssh.Client) (*ssh.Session, equipment.Code) {
	session, e := client.NewSession()
	if e != nil {
		var denied *ssh.OpenChannelError
		if errors.As(e, &denied) && denied.Reason == ssh.Prohibited {
			return nil, equipment.RadioCodeRemotePermissionDenied
		}
		return nil, equipment.RadioCodeSSHConnectionLost
	}
	return session, equipment.OK
}

func (b *outputBudget) overflowed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.overflow
}
func logPPPingExecution(command string, e error, text, errText string) {
	if strings.Contains(command, "/tool ping address=") || strings.Contains(command, "/ping address=") {
		exit := -1
		var status *ssh.ExitError
		if e == nil {
			exit = 0
		} else if errors.As(e, &status) {
			exit = status.ExitStatus()
		}
		// Structural diagnostics only; no command, target, reply, credential
		// or remote error text is written to the log.
		log.Printf("routerssh ping execution: exit=%d stdout=%d stderr=%d esc=%d",
			exit, len(text), len(errText), strings.Count(text, "\x1b"))
	}
}

func (r *ppCommandRunner) metrics() (int, int) {
	r.budget.mu.Lock()
	defer r.budget.mu.Unlock()
	return *r.commands, r.budget.n
}
func (r *ppCommandRunner) tighten(bytes int) {
	budget := r.budget
	budget.mu.Lock()
	defer budget.mu.Unlock()
	next := budget.n + bytes
	if budget.limit == 0 || next < budget.limit {
		budget.limit = next
	}
}
