//go:build !windows

package presentation

import (
	"context"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type desktopTerminal struct {
	wire          *ipc.ConsoleClient
	collectorPing bool
}

func (a *App) TerminalOpen(ctx context.Context, profile, activation, device, user, password string) TerminalResult {
	if win := consoleCaller(ctx); win == nil || !a.terminals.ownsWindow(win.ID()) {
		return TerminalResult{Code: "CANCELLED"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	client, ok := a.client.(*ipc.AccountClient)
	if !ok {
		return TerminalResult{Code: string(foundation.Unavailable)}
	}
	start := ipc.TerminalStart{Device: device, User: user, Password: password}
	stream, code := a.openConsoleLocked(func(ctx context.Context) (*ipc.ConsoleClient, foundation.Code) {
		return client.OpenTerminal(ctx, profile, activation, start)
	})
	password = ""
	if code != foundation.OK {
		return TerminalResult{Code: string(code)}
	}
	return a.terminalResult(ctx, &desktopTerminal{wire: stream})
}

func (t *desktopTerminal) next() TerminalEvent {
	event, err := t.wire.Next()
	if err != nil {
		if t.collectorPing {
			return TerminalEvent{Kind: "ended", Code: string(ipc.CollectorUnavailable)}
		}
		return TerminalEvent{Kind: "ended", Code: string(equipment.RadioCodeSSHConnectionLost)}
	}
	return TerminalEvent{Kind: event.Kind, Code: string(event.Code), Data: event.Data, Info: (*TerminalInfo)(event.Info)}
}

func (t *desktopTerminal) send(input TerminalInput) bool {
	return t.wire.Send(ipc.ConsoleInput(input)) == nil
}
func (t *desktopTerminal) close() { t.wire.Close() }

func (a *App) devicePingOrigin() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pingUsesCollectorLocked() {
		return "Do coletor"
	}
	return "Deste computador"
}

func (a *App) pingUsesCollectorLocked() bool {
	return a.collector != nil && a.collector.remote != nil && a.client == a.collector.remote
}

func (a *App) TerminalPing(ctx context.Context, profile, activation string, start TerminalPingStart) TerminalResult {
	if win := consoleCaller(ctx); win == nil || !a.terminals.ownsWindow(win.ID()) {
		return TerminalResult{Code: "CANCELLED"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	client, ok := a.client.(*ipc.AccountClient)
	if !ok {
		return TerminalResult{Code: string(foundation.Unavailable)}
	}
	usesCollector := a.pingUsesCollectorLocked()
	stream, code := a.openConsoleLocked(func(ctx context.Context) (*ipc.ConsoleClient, foundation.Code) {
		return client.OpenPing(ctx, profile, activation, ipc.PingStart(start))
	})
	if code != foundation.OK {
		return TerminalResult{Code: string(code)}
	}
	return a.terminalResult(ctx, &desktopTerminal{wire: stream, collectorPing: usesCollector})
}

func (a *App) openConsoleLocked(open func(context.Context) (*ipc.ConsoleClient, foundation.Code)) (*ipc.ConsoleClient, foundation.Code) {
	if a.switchingCompany {
		return nil, foundation.ProfileChanged
	}
	ctx := a.bindingContextLocked()
	generation := a.ppGeneration
	a.mu.Unlock()
	stream, code := open(ctx)
	a.mu.Lock()
	if generation != a.ppGeneration {
		if stream != nil {
			stream.Close()
		}
		return nil, foundation.ProfileChanged
	}
	return stream, code
}
