//go:build windows

package presentation

type collectorDesktop struct{}

func (*App) CollectorContact() bool { return false }

func applyCollectorAccount(_ *Result, _ ipcResponse) {}

func (a *App) collectorAccountResult(_ ipcRequest, r ipcResponse) Result { return accountResult(r) }

func (a *App) registeredCollectorOperation(_ ipcRequest) (Result, bool) { return Result{}, false }

type CollectorReadHealthView struct {
	Code string `json:"code"`
}

func (a *App) CollectorHealth() CollectorReadHealthView {
	return CollectorReadHealthView{Code: "SERVICE_UNAVAILABLE"}
}

type NetworkServiceView struct {
	Code string `json:"code"`
}

func (a *App) NetworkServiceStatus() NetworkServiceView {
	return NetworkServiceView{Code: "SERVICE_UNAVAILABLE"}
}

func (a *App) NetworkServiceLink(_, _ string) NetworkServiceView {
	return NetworkServiceView{Code: "SERVICE_UNAVAILABLE"}
}

func (a *App) NetworkServiceUnlink() NetworkServiceView {
	return NetworkServiceView{Code: "SERVICE_UNAVAILABLE"}
}
