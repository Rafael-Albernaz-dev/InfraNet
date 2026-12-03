package presentation

import (
	"strings"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
)

type CollectorExistingRequest struct {
	Host, Fingerprint, Admin, AdminPassword, Company string
	Port                                             uint16
}

// CollectorUseExisting creates the company with an already enrolled administrator.
func (a *App) CollectorUseExisting(req CollectorExistingRequest) Result {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	c := a.collector
	if c == nil || !access.ValidName(req.Company) || !access.ValidName(req.Admin) {
		return Result{Code: "INVALID_REQUEST"}
	}
	id, server := matchingInstallSite(c.config, req)
	if id == "" {
		return Result{Code: "COLLECTOR_NOT_REGISTERED"}
	}
	q := ipc.Request{Op: "access.login", Name: req.Admin, Password: req.AdminPassword, Remember: true}
	ctx := a.ctx
	login := withoutAppLock(a, func() collectorLoginResult { return c.authenticateSite(ctx, id, q) })
	if login.view.CollectorRole != string(access.RoleAdmin) || !login.view.Authenticated || login.view.MustChangePassword {
		if login.client != nil {
			login.client.CloseCollectorRelay()
		}
		if login.view.Code != "OK" {
			return login.view
		}
		return Result{Code: "DENIED"}
	}
	return a.createOnExistingCollector(id, server, login, req.Company)
}

func matchingInstallSite(config collectorConfiguration, req CollectorExistingRequest) (string, ipc.DesktopCollector) {
	for id, server := range config.Servers {
		if server.Host == req.Host && server.Port == req.Port && server.Fingerprint == req.Fingerprint &&
			strings.EqualFold(server.User, req.Admin) {
			return id, server
		}
	}
	return "", ipc.DesktopCollector{}
}

func (a *App) createOnExistingCollector(id string, server ipc.DesktopCollector, login collectorLoginResult, company string) Result {
	client := login.client
	before := make(map[string]bool, len(login.view.Companies))
	for _, item := range login.view.Companies {
		before[item.ID] = true
	}
	r := a.callOnClientLocked(a.ctx, client, ipc.Request{Op: "company.create", Name: company})
	view := accountResult(r)
	if r.Code != "OK" {
		client.CloseCollectorRelay()
		return view
	}
	for _, item := range view.Companies {
		if !before[item.ID] && item.Name == company {
			return a.activateCompany(client, ipc.Request{Op: "company.select", Name: item.ID}, id, server)
		}
	}
	client.CloseCollectorRelay()
	return Result{Code: "SERVICE_UNAVAILABLE"}
}

func (a *App) CollectorCreateLocal(company string) Result {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	c := a.collector
	if c == nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	view := accountResult(a.callOnClientLocked(a.ctx, c.local, ipc.Request{Op: "access.bootstrap"}))
	if !view.Authenticated {
		return Result{Code: "UNAUTHENTICATED"}
	}
	before := make(map[string]bool, len(view.Companies))
	for _, item := range view.Companies {
		before[item.ID] = true
	}
	view = accountResult(a.callOnClientLocked(a.ctx, c.local, ipc.Request{Op: "company.create", Name: company}))
	if view.Code != "OK" {
		return view
	}
	for _, item := range view.Companies {
		if !before[item.ID] && item.Name == company {
			return a.activateCompany(c.local, ipc.Request{Op: "company.select", Name: item.ID}, "", ipc.DesktopCollector{})
		}
	}
	return Result{Code: "SERVICE_UNAVAILABLE"}
}
