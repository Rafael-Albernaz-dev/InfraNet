//go:build !windows

package presentation

import (
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type desktopTerminal struct{ wire *ipc.ConsoleClient }

func (a *App) TerminalOpen(profile, activation, device, user, password string) TerminalResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	client, ok := a.client.(*ipc.AccountClient)
	if !ok {
		return TerminalResult{Code: string(foundation.Unavailable)}
	}
	stream, code := client.OpenTerminal(a.ctx, profile, activation,
		ipc.TerminalStart{Device: device, User: user, Password: password})
	password = ""
	if code != foundation.OK {
		return TerminalResult{Code: string(code)}
	}
	return TerminalResult{Code: string(code), ID: a.terminals.add(&desktopTerminal{wire: stream})}
}

func (t *desktopTerminal) next() TerminalEvent {
	event, err := t.wire.Next()
	if err != nil {
		return TerminalEvent{Kind: "ended", Code: string(equipment.RadioCodeSSHConnectionLost)}
	}
	return TerminalEvent{Kind: event.Kind, Code: string(event.Code), Data: event.Data, Info: (*TerminalInfo)(event.Info)}
}

func (t *desktopTerminal) send(input TerminalInput) bool {
	return t.wire.Send(ipc.ConsoleInput(input)) == nil
}
func (t *desktopTerminal) close() { t.wire.Close() }

func (a *App) TerminalPing(profile, activation string, start TerminalPingStart) TerminalResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	client, ok := a.client.(*ipc.AccountClient)
	if !ok {
		return TerminalResult{Code: string(foundation.Unavailable)}
	}
	stream, code := client.OpenPing(a.ctx, profile, activation, ipc.PingStart(start))
	if code != foundation.OK {
		return TerminalResult{Code: string(code)}
	}
	return TerminalResult{Code: string(code), ID: a.terminals.add(&desktopTerminal{wire: stream})}
}
