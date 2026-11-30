//go:build windows

package presentation

type collectorDesktop struct{}

func applyCollectorAccount(_ *Result, _ ipcResponse) {}

func (a *App) collectorAccountResult(_ ipcRequest, r ipcResponse) Result { return accountResult(r) }
