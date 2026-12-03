package presentation

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

type collectorLoginResult struct {
	view   Result
	client *ipc.AccountClient
	since  time.Time
}

const localLoginTarget = "local"

func collectorLoginTarget(cfg collectorConfiguration, hasLocal bool) (string, bool) {
	if cfg.SelectedCompany != "" {
		if !cfg.OnServer && hasLocal {
			return localLoginTarget, true
		}
		if site, ok := cfg.Companies[cfg.SelectedCompany]; ok && site.Collector == cfg.ActiveCollector {
			// ignored: only the presence of a registered destination matters.
			if _, exists := cfg.Servers[site.Collector]; exists {
				return site.Collector, true
			}
		}
	}
	switch {
	case hasLocal && len(cfg.Servers) == 0:
		return localLoginTarget, true
	case !hasLocal && len(cfg.Servers) == 1:
		for id := range cfg.Servers {
			return id, true
		}
	}
	return "", false
}

func (c *collectorDesktop) loginChoices(hasLocal bool) []ipcCompany {
	// ignored: only whether a choice is required matters.
	if _, ok := collectorLoginTarget(c.config, hasLocal); ok {
		return nil
	}
	var out []ipcCompany
	if hasLocal && len(c.config.LocalCompanies) > 0 {
		out = append(out, c.config.LocalCompanies...)
	} else if hasLocal {
		out = append(out, ipcCompany{ID: localLoginTarget, Name: "Conta local deste computador"})
	}
	for _, id := range slices.Sorted(maps.Keys(c.config.Companies)) {
		link := c.config.Companies[id]
		// ignored: a link needs a registered site.
		if _, exists := c.config.Servers[link.Collector]; exists {
			out = append(out, ipcCompany{ID: id, Name: link.Name})
		}
	}
	return out
}

func (c *collectorDesktop) authenticateSite(ctx context.Context, id string, q ipcRequest) collectorLoginResult {
	client, err := c.siteClient(id, c.config.Servers[id])
	if err != nil {
		return collectorLoginResult{view: Result{Code: string(foundation.Unavailable)}, since: time.Now()}
	}
	view := accountResult(client.Call(ctx, q))
	if !view.Authenticated || !view.MustChangePassword {
		client.CloseCollectorRelay()
	}
	return collectorLoginResult{view: view, client: client, since: time.Now()}
}

func (a *App) loginRegisteredCollectors(q ipcRequest) Result {
	c := a.collector
	status := accountResult(a.callOnClientLocked(a.ctx, c.local, ipc.Request{Op: "access.bootstrap"}))
	id, ok := collectorLoginTarget(c.config, status.Code != "OK" || !status.Setup)
	if !ok {
		return collectorLoginFailure()
	}
	if id == localLoginTarget {
		return a.loginRegisteredLocal(c.config.SelectedCompany, q)
	}
	return a.loginChosenCollector(id, c.config.SelectedCompany, q)
}

func collectorLoginFailure() Result {
	return Result{Code: string(foundation.Unauthenticated), Companies: []ipcCompany{}}
}

func (a *App) loginRegisteredLocal(company string, q ipcRequest) Result {
	c := a.collector
	view := accountResult(a.callOnClientLocked(a.ctx, c.local, q))
	if !view.Authenticated {
		return collectorLoginFailure()
	}
	if company == localLoginTarget || c.config.OnServer {
		company = view.Profile
	}
	return a.openAfterLogin(c.local, "", company, view)
}

func (a *App) loginChosenCollector(id, company string, q ipcRequest) Result {
	c := a.collector
	site := c.config.Servers[id]
	if !strings.EqualFold(site.User, q.Name) {
		return collectorLoginFailure()
	}
	ctx := a.ctx
	login := withoutAppLock(a, func() collectorLoginResult { return c.authenticateSite(ctx, id, q) })
	if !login.view.Authenticated {
		return collectorLoginFailure()
	}
	if c.config.Companies[company].Collector != id {
		company = login.view.Profile
	}
	return a.openAfterLogin(login.client, id, company, login.view)
}

func (a *App) openAfterLogin(client *ipc.AccountClient, id, company string, view Result) Result {
	c := a.collector
	site := c.config.Servers[id]
	if !view.MustChangePassword && company != "" && view.Profile != company {
		return a.activateCompany(client, ipc.Request{Op: "company.select", Name: company}, id, site)
	}
	if err := a.useCompanyClient(client, id, view.Profile, site); err != nil {
		return Result{Code: string(foundation.Unavailable)}
	}
	if view.MustChangePassword {
		return c.applyCollectorSession("access.login", view)
	}
	a.recordAuthenticatedCompanies(c, &view)
	view.CollectorWorkflows, view.OpenCompany = true, view.Profile != ""
	view.CollectorHost = site.Host
	return view
}

func (a *App) enterCompanyList(view Result, results map[string]collectorLoginResult) {
	c := a.collector
	c.closeCollectorHealth()
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.remote = nil
	view.Profile, view.Activation = "", ""
	c.localCompanies, c.loginResults = results[""].view.Companies, results
	view.CollectorWorkflows = true
	c.addCompanyAccess(&view)
	c.detached = &view
	a.client = c.local
}

func (c *collectorDesktop) addCompanyAccess(view *Result) {
	if len(c.config.Servers) == 0 {
		return
	}
	view.Companies = c.companyList(view.Name, c.localCompanies)
	view.CompanyAccess = make(map[string]CompanyAccess, len(view.Companies))
	for _, company := range view.Companies {
		link, found := c.config.Companies[company.ID]
		if !found {
			status := "local"
			if c.config.OnServer && !c.localAuthenticated {
				status = "login"
			}
			view.CompanyAccess[company.ID] = CompanyAccess{Status: status}
			continue
		}
		view.CompanyAccess[company.ID] = c.companyAccess(link.Collector, link.Role, view.Profile == company.ID)
	}
}

func (c *collectorDesktop) companyAccess(id, role string, active bool) CompanyAccess {
	site := c.config.Servers[id]
	out := CompanyAccess{Host: site.Host, Role: role, Status: "login"}
	login, tried := c.loginResults[id]
	switch {
	case active && c.detached == nil:
		out.Status = "connected"
	case tried && login.view.Authenticated, !tried && c.hasRegisteredGrant(id):
		out.Status = "remembered"
	case tried && collectorContactFailed(foundation.Code(login.view.Code)):
		out.Status, out.Since = "unreachable", login.since.Format(time.RFC3339)
	}
	return out
}

func collectorContactFailed(code foundation.Code) bool {
	switch code {
	case foundation.Deadline, foundation.Unavailable, ipc.CollectorUnavailable, ipc.CollectorRelayLimit:
		return true
	default:
		return false
	}
}

func (c *collectorDesktop) companyList(user string, local []ipcCompany) []ipcCompany {
	out := slices.Clone(local)
	for _, id := range slices.Sorted(maps.Keys(c.config.Companies)) {
		link := c.config.Companies[id]
		if strings.EqualFold(c.config.Servers[link.Collector].User, user) &&
			!slices.ContainsFunc(out, func(company ipcCompany) bool { return company.ID == id }) {
			out = append(out, ipcCompany{ID: id, Name: link.Name})
		}
	}
	return out
}

func (a *App) selectRegisteredCollector(q ipcRequest) Result {
	c := a.collector
	link, remote := c.config.Companies[q.Name]
	site := c.config.Servers[link.Collector]
	if !remote {
		return a.activateCompany(c.local, q, "", site)
	}
	login := c.loginResults[link.Collector]
	client, err := c.companyClient(link.Collector, site, login.client)
	if err != nil {
		return Result{Code: string(foundation.Unavailable)}
	}
	return a.activateCompany(client, q, link.Collector, site)
}

func (c *collectorDesktop) companyClient(
	id string, server ipc.DesktopCollector, existing *ipc.AccountClient,
) (*ipc.AccountClient, error) {
	if c.config.ActiveCollector == id && c.detached == nil && c.remote != nil {
		return c.remote, nil
	}
	if existing != nil {
		return existing, nil
	}
	return c.siteClient(id, server)
}

func (a *App) activateCompany(
	client *ipc.AccountClient, q ipcRequest, id string, server ipc.DesktopCollector,
) Result {
	c := a.collector
	login := a.callOnClientLocked(a.ctx, client, ipc.Request{Op: "access.bootstrap"})
	if login.Code != foundation.OK {
		return Result{Code: string(login.Code)}
	}
	if login.Data == nil || !login.Data.Authenticated {
		// The server rejected any remembered grant before returning the public bootstrap.
		if err := client.ForgetDesktopSession(); err != nil {
			client.CloseCollectorRelay()
			return Result{Code: string(foundation.Unavailable)}
		}
		client.CloseCollectorRelay()
		return Result{Code: string(foundation.Unauthenticated)}
	}
	r := a.callOnClientLocked(a.ctx, client, q)
	if r.Code != foundation.OK {
		if c.remote != client {
			client.CloseCollectorRelay()
		}
		return Result{Code: string(r.Code)}
	}
	if err := a.useCompanyClient(client, id, q.Name, server); err != nil {
		return Result{Code: string(foundation.Unavailable)}
	}
	view := a.collectorAccountResult(q, r)
	view.OpenCompany = true
	return view
}

func (a *App) useCompanyClient(client *ipc.AccountClient, id, company string, server ipc.DesktopCollector) error {
	c := a.collector
	next := c.config
	if id != "" {
		next.LogoutPending = slices.DeleteFunc(slices.Clone(next.LogoutPending), func(pending string) bool {
			return pending == id
		})
	}
	next.OnServer, next.Host, next.ActiveCollector, next.SelectedCompany = id != "", server.Host, id, company
	if err := c.saveSite(next); err != nil {
		client.CloseCollectorRelay()
		return err
	}
	if c.remote != nil && c.remote != client {
		c.remote.CloseCollectorRelay()
	}
	c.remote, c.detached, a.client = nil, nil, client
	if id != "" {
		c.remote = client
	} else {
		c.localAuthenticated = true
	}
	return nil
}

func (a *App) registeredCollectorOperation(q ipcRequest) (Result, bool) {
	c := a.collector
	if c == nil || len(c.config.Servers) == 0 {
		return Result{}, false
	}
	switch q.Op {
	case "access.login":
		return a.loginRegisteredCollectors(q), true
	case "access.bootstrap":
		c.retryCollectorLogouts(a.ctx)
		if c.detached != nil {
			return *c.detached, true
		}
		return a.resumeRegisteredCompany()
	case "company.select":
		return a.selectRegisteredCollector(q), true
	case "access.logout":
		return a.logoutRegisteredCollectors(q), true
	}
	return Result{}, false
}

func (a *App) logoutRegisteredCollectors(q ipcRequest) Result {
	c := a.collector
	c.closeCollectorHealth()
	local := a.callOnClientLocked(a.ctx, c.local, q)
	if local.Code != foundation.OK && local.Code != foundation.Unauthenticated {
		return Result{Code: string(local.Code)}
	}
	if err := c.local.ForgetDesktopSession(); err != nil {
		return Result{Code: string(foundation.Unavailable)}
	}
	next := c.config
	next.LogoutPending = slices.Sorted(maps.Keys(next.Servers))
	if err := c.saveSite(next); err != nil {
		return Result{Code: string(foundation.Unavailable)}
	}
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.remote, c.detached, c.loginResults = nil, nil, nil
	c.localAuthenticated = false
	a.client = c.local
	c.provisional = Result{}
	a.updateRecoveryAfterCall(q, ipc.Response{Code: foundation.Unauthenticated})
	c.nextLogoutRetry = time.Time{}
	c.retryCollectorLogouts(a.ctx)
	return Result{Code: "OK", Theme: "light", CollectorWorkflows: true, Companies: []ipcCompany{},
		PendingCollectorLogouts: len(c.config.LogoutPending), LoginChoices: c.loginChoices(true)}
}

func (c *collectorDesktop) retryCollectorLogouts(parent context.Context) {
	if len(c.config.LogoutPending) == 0 || time.Now().Before(c.nextLogoutRetry) {
		return
	}
	c.nextLogoutRetry = time.Now().Add(10 * time.Second)
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	next := c.config
	next.LogoutPending = nil
	for _, id := range c.config.LogoutPending {
		if !c.confirmCollectorLogout(ctx, id) {
			next.LogoutPending = append(next.LogoutPending, id)
		}
	}
	// A failed write leaves the pending confirmations for the next idempotent retry.
	if !slices.Equal(c.config.LogoutPending, next.LogoutPending) {
		// ignored: the previous registry preserves the queued work if persistence fails.
		_ = c.saveSite(next)
	}
}

func (c *collectorDesktop) confirmCollectorLogout(ctx context.Context, id string) bool {
	site, ok := c.config.Servers[id]
	if !ok {
		return true
	}
	client, err := c.siteClient(id, site)
	if err != nil {
		return false
	}
	defer client.CloseCollectorRelay()
	if err := client.ForgetDesktopSession(); err != nil {
		return false
	}
	return client.Call(ctx, ipc.Request{Op: "access.logout"}).Code == foundation.OK
}

func (a *App) resumeRegisteredCompany() (Result, bool) {
	c := a.collector
	if c.remote == nil || c.config.SelectedCompany == "" {
		return Result{}, false
	}
	if slices.Contains(c.config.LogoutPending, c.config.ActiveCollector) {
		return Result{Code: "OK", CollectorWorkflows: true, PendingCollectorLogouts: len(c.config.LogoutPending)}, true
	}
	profile := c.config.SelectedCompany
	status := a.callOnClientLocked(a.ctx, c.remote, ipc.Request{Op: "access.bootstrap"})
	if status.Code == foundation.OK && status.Data != nil && status.Data.Authenticated && status.Data.Profile != profile {
		status = a.callOnClientLocked(a.ctx, c.remote, ipc.Request{Op: "company.select", Name: profile})
	}
	return a.collectorAccountResult(ipc.Request{Op: "access.bootstrap"}, status), true
}

func (a *App) CollectorLoginCompany(id, name, password string, remember bool) Result {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	c := a.collector
	if c == nil {
		return collectorLoginFailure()
	}
	q := ipc.Request{Op: "access.login", Name: name, Password: password, Remember: remember}
	if link, found := c.config.Companies[id]; found {
		return a.loginChosenCollector(link.Collector, id, q)
	}
	return a.loginRegisteredLocal(id, q)
}
