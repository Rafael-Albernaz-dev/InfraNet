//go:build windows

package presentation

type collectorDesktop struct{}

func (*App) CollectorContact() bool { return false }

func applyCollectorAccount(_ *Result, _ ipcResponse) {}

func (a *App) collectorAccountResult(_ ipcRequest, r ipcResponse) Result { return accountResult(r) }

func (a *App) registeredCollectorOperation(_ ipcRequest) (Result, bool) { return Result{}, false }
