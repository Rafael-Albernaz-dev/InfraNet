package ipc

import (
	"context"
	"log"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/terminal"
)

type terminalRecorder func(context.Context, string, string, terminal.Receipt) equipment.Code

type consoleAudit struct {
	write    terminalRecorder
	scope    consoleScope
	history  terminal.EchoHistory
	ready    chan terminal.HistoryEntry
	operator string
	computer string
}

func newConsoleAudit(s *consoleServer, ctx context.Context, scope consoleScope, device equipment.Device) *consoleAudit {
	a := &consoleAudit{write: s.record, scope: scope, history: terminal.EchoHistory{Dialect: routerssh.TerminalDialect(device)},
		ready: make(chan terminal.HistoryEntry, 64)}
	if s.daemon.collector != nil {
		a.operator, a.computer = s.daemon.account.Actor(ctx, scope.uid, scope.account)
	} else if s.hooks.AccountName != nil {
		a.operator = s.hooks.AccountName(ctx)
	}
	return a
}

func (a *consoleAudit) terminalOutput(data []byte) {
	a.queue(a.history.Observe(data))
}

func (a *consoleAudit) queue(entries []terminal.HistoryEntry) {
	for _, line := range entries {
		select {
		case a.ready <- line:
		default:
			log.Printf("terminal audit device=%s code=BUSY", a.scope.device)
		}
	}
}

func (a *consoleAudit) record(r terminal.Receipt) {
	if a.write == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), Budget)
	defer cancel()
	r.Operator, r.Computer, r.At = a.operator, a.computer, time.Now()
	if code := a.write(ctx, a.scope.account.Profile, a.scope.device, r); code != equipment.OK {
		log.Printf("terminal audit device=%s event=%s code=%s", a.scope.device, r.Kind, code)
	}
}

func (a *consoleAudit) command(entry terminal.HistoryEntry) {
	if entry.Unrecognized {
		a.record(terminal.Receipt{Kind: terminal.Unrecognized})
		return
	}
	a.record(terminal.Receipt{Kind: terminal.Command, Line: entry.Line})
}

func (a *consoleAudit) close(opened time.Time, code equipment.Code) {
	for {
		select {
		case line := <-a.ready:
			a.command(line)
		default:
			if a.history.Finish() {
				a.record(terminal.Receipt{Kind: terminal.Unrecognized})
			}
			a.record(terminal.Receipt{Kind: terminal.Closed, Duration: time.Since(opened), Reason: terminalCloseReason(code)})
			return
		}
	}
}

func terminalCloseReason(code equipment.Code) string {
	switch code {
	case equipment.Changed:
		return "troca de empresa"
	case equipment.Cancelled:
		return "fechou"
	case terminalIdle:
		return "tempo parado"
	default:
		return "conexão perdida"
	}
}
