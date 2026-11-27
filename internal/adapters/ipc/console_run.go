package ipc

import (
	"context"
	"sync/atomic"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
)

const terminalIdle equipment.Code = "TERMINAL_IDLE"

type consoleActivity struct {
	audit  *consoleAudit
	writer *consoleWriter
	last   atomic.Int64
	start  time.Time
}

func newConsoleActivity(w *consoleWriter, audit *consoleAudit) *consoleActivity {
	return &consoleActivity{writer: w, audit: audit, start: time.Now()}
}

func (a *consoleActivity) touch() { a.last.Store(int64(time.Since(a.start))) }

func (a *consoleActivity) Write(data []byte) (int, error) {
	a.touch()
	a.audit.terminalOutput(data)
	return a.writer.Write(data)
}

type consoleRun struct {
	session  *routerssh.Interactive
	writer   *consoleWriter
	activity *consoleActivity
	check    func() equipment.Code
	input    <-chan ConsoleInput
	audit    *consoleAudit
}

func runTerminal(ctx context.Context, run consoleRun) equipment.Code {
	stop := context.AfterFunc(ctx, run.session.Close)
	defer stop()
	exited := make(chan struct{})
	go func() {
		// ignored: every remote exit closes the stream with the same lost status.
		_ = run.session.Wait()
		close(exited)
	}()
	handled := make(chan equipment.Code, 1)
	go func() { handled <- run.handleTerminalInput(ctx) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			return equipment.Cancelled
		case <-exited:
			return equipment.RadioCodeSSHConnectionLost
		case line := <-run.audit.ready:
			run.audit.command(line)
		case code := <-handled:
			return code
		case <-ticker.C:
			if code := run.tick(&warned); code != equipment.OK {
				return code
			}
		}
	}
}

func (r consoleRun) tick(warned *bool) equipment.Code {
	if code := r.check(); code != equipment.OK {
		return code
	}
	idle := time.Since(r.activity.start.Add(time.Duration(r.activity.last.Load())))
	if idle >= 30*time.Minute {
		return terminalIdle
	}
	next := idle >= 29*time.Minute
	if next != *warned {
		*warned = next
		kind := "active"
		if next {
			kind = "idle"
		}
		if err := r.writer.send(ConsoleEvent{Kind: kind}); err != nil {
			return equipment.Cancelled
		}
	}
	return equipment.OK
}

func (r consoleRun) handleTerminalInput(ctx context.Context) equipment.Code {
	for {
		select {
		case <-ctx.Done():
			return equipment.Cancelled
		case frame := <-r.input:
			if code := r.check(); code != equipment.OK {
				return code
			}
			if !r.handleFrame(frame) {
				return equipment.RadioCodeSSHConnectionLost
			}
		}
	}
}

func (r consoleRun) handleFrame(frame ConsoleInput) bool {
	switch frame.Kind {
	case "resize":
		return r.session.Resize(frame.Columns, frame.Rows) == nil
	case "continue":
		r.activity.touch()
		return true
	case "input":
		r.audit.queue(r.audit.history.Input(frame.Data))
		r.activity.touch()
		n, err := r.session.Write(frame.Data)
		return err == nil && n == len(frame.Data)
	}
	return false
}
