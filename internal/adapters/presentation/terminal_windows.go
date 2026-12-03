package presentation

import "context"

func (*App) devicePingOrigin() string { return "Deste computador" }

func (a *App) TerminalOpen(_ context.Context, _, _, _, _, _ string) TerminalResult {
	return TerminalResult{Code: "SERVICE_UNAVAILABLE"}
}

func (a *App) TerminalPing(_ context.Context, _, _ string, _ TerminalPingStart) TerminalResult {
	return TerminalResult{Code: "SERVICE_UNAVAILABLE"}
}
