package presentation

func (a *App) TerminalOpen(_, _, _, _, _ string) TerminalResult {
	return TerminalResult{Code: "SERVICE_UNAVAILABLE"}
}

func (a *App) TerminalPing(_, _ string, _ TerminalPingStart) TerminalResult {
	return TerminalResult{Code: "SERVICE_UNAVAILABLE"}
}
