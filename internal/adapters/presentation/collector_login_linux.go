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

func matchingCollectorSites(sites map[string]ipc.DesktopCollector, name string) []string {
	var ids []string
	for id, site := range sites {
		if strings.EqualFold(site.User, name) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func authenticateCollectorSites(
	ctx context.Context, ids []string, authenticate func(context.Context, string) collectorLoginResult,
) map[string]collectorLoginResult {
	type attempt struct {
		id     string
		result collectorLoginResult
	}
	replies := make(chan attempt, len(ids))
	for _, id := range ids {
		go func() {
			ctx, cancel := context.WithTimeout(ctx, collectorLoginTimeout)
			defer cancel()
			replies <- attempt{id, authenticate(ctx, id)}
		}()
	}
	results := make(map[string]collectorLoginResult, len(ids))
	for range ids {
		reply := <-replies
		results[reply.id] = reply.result
	}
	return results
}

func (c *collectorDesktop) authenticateSite(ctx context.Context, id string, q ipcRequest) collectorLoginResult {
	client, err := c.siteClient(id, c.config.Servers[id])
	if err != nil {
		return collectorLoginResult{view: Result{Code: string(foundation.Unavailable)}, since: time.Now()}
	}
	defer client.CloseCollectorRelay()
	view := accountResult(client.Call(ctx, q))
	return collectorLoginResult{view: view, client: client, since: time.Now()}
}

func (a *App) loginRegisteredCollectors(q ipcRequest) Result {
	c := a.collector
	ids := matchingCollectorSites(c.config.Servers, q.Name)
	both := append(slices.Clone(ids), "")
	ctx := a.ctx
	results := withoutAppLock(a, func() map[string]collectorLoginResult {
		return authenticateCollectorSites(ctx, both, func(ctx context.Context, id string) collectorLoginResult {
			if id == "" {
				return collectorLoginResult{view: accountResult(c.local.Call(ctx, q)), client: c.local, since: time.Now()}
			}
			return c.authenticateSite(ctx, id, q)
		})
	})
	view := results[""].view
	for _, id := range ids {
		match := results[id].view
		if match.Authenticated {
			if !view.Authenticated {
				view = match
			}
			// ignored: the stored entries remain readable if updating their metadata fails.
			_ = c.saveSite(c.withSite(id, c.config.Servers[id], match))
		}
	}
	if !view.Authenticated {
		return Result{Code: string(foundation.Unauthenticated), Companies: []ipcCompany{}}
	}
	a.enterCompanyList(view, results)
	return *c.detached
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
			view.CompanyAccess[company.ID] = CompanyAccess{Status: "local"}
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
	case tried && (login.view.Code == string(foundation.Deadline) || login.view.Code == string(foundation.Unavailable)):
		out.Status, out.Since = "unreachable", login.since.Format(time.RFC3339)
	}
	return out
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
	login, tried := c.loginResults[link.Collector]
	if tried && !login.view.Authenticated {
		return Result{Code: login.view.Code}
	}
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
	next := c.config
	next.OnServer, next.Host, next.ActiveCollector, next.SelectedCompany = id != "", server.Host, id, q.Name
	if err := c.saveSite(next); err != nil {
		client.CloseCollectorRelay()
		return Result{Code: string(foundation.Unavailable)}
	}
	if c.remote != nil && c.remote != client {
		c.remote.CloseCollectorRelay()
	}
	c.remote, c.detached, a.client = nil, nil, client
	if id != "" {
		c.remote = client
	}
	return a.collectorAccountResult(q, r)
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
	// ignored: a collector may be unreachable; the PC still clears its local access.
	_ = a.callClientLocked(q)
	if err := c.local.ForgetDesktopSession(); err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	for id, server := range c.config.Servers {
		client, err := c.siteClient(id, server)
		if err != nil || client.ForgetDesktopSession() != nil {
			return Result{Code: "SERVICE_UNAVAILABLE"}
		}
	}
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.remote, c.detached, c.loginResults = nil, nil, nil
	a.client = c.local
	c.provisional = Result{}
	a.updateRecoveryAfterCall(q, ipc.Response{Code: foundation.Unauthenticated})
	return Result{Code: "OK", Theme: "light", CollectorWorkflows: true, Companies: []ipcCompany{}}
}

func (a *App) resumeRegisteredCompany() (Result, bool) {
	c := a.collector
	if c.remote == nil || c.config.SelectedCompany == "" {
		return Result{}, false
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
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	link, found := c.config.Companies[id]
	site := c.config.Servers[link.Collector]
	q := ipc.Request{Op: "access.login", Name: name, Password: password, Remember: remember}
	if !found {
		r := a.callOnClientLocked(a.ctx, c.local, q)
		if r.Code != "OK" {
			return accountResult(r)
		}
		return a.activateCompany(c.local, ipc.Request{Op: "company.select", Name: id}, "", site)
	}
	if !strings.EqualFold(site.User, name) {
		return Result{Code: "UNAUTHENTICATED"}
	}
	ctx := a.ctx
	login := withoutAppLock(a, func() collectorLoginResult { return c.authenticateSite(ctx, link.Collector, q) })
	if !login.view.Authenticated {
		return login.view
	}
	if c.loginResults == nil {
		c.loginResults = make(map[string]collectorLoginResult)
	}
	c.loginResults[link.Collector] = login
	return a.activateCompany(login.client, ipc.Request{Op: "company.select", Name: id}, link.Collector, site)
}
