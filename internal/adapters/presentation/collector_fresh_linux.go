package presentation

import (
	"context"
	"errors"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/collectorssh"
	"infradesktop/internal/adapters/ipc"
)

type freshCollector struct {
	req     CollectorInstallRequest
	server  ipc.DesktopCollector
	id      string
	client  *ipc.AccountClient
	public  string
	profile string
}

func (a *App) prepareFreshCollector(req CollectorInstallRequest, key ssh.PublicKey) (freshCollector, error) {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	profile := ""
	if req.Action == "migrate" {
		if a.client != c.local {
			return freshCollector{}, errors.New("migration needs a selected local company")
		}
		view := accountResult(a.callOnClientLocked(a.ctx, c.local, ipc.Request{Op: "access.bootstrap"}))
		if !view.Authenticated || view.Profile == "" {
			return freshCollector{}, errors.New("migration needs a selected local company")
		}
		req.Admin, profile = view.Name, view.Profile
	}
	server := ipc.DesktopCollector{Host: req.Host, Port: req.Port, Fingerprint: req.Fingerprint, User: req.Admin}
	id, err := c.pinSite(server, key)
	if err != nil {
		return freshCollector{}, err
	}
	// ignored: the registry already determines the local identity path.
	_, public, err := collectorMachineKey(filepath.Join(c.dir, id))
	if err != nil {
		return freshCollector{}, err
	}
	client, err := c.siteClient(id, server)
	return freshCollector{req: req, server: server, id: id, client: client, public: public, profile: profile}, err
}

func (a *App) installFreshCollector(
	ctx context.Context, job *collectorInstallJob, installer *collectorssh.Installer, req CollectorInstallRequest, key ssh.PublicKey,
) {
	fresh, err := a.prepareFreshCollector(req, key)
	if err != nil {
		job.finish(Result{}, "SERVICE_UNAVAILABLE", false)
		return
	}
	defer fresh.client.CloseCollectorRelay()
	if err = job.stage(ctx, installer, fresh.public); err != nil {
		job.finish(Result{}, "PACKAGE_FAILED", false)
		return
	}
	writer := &collectorProgressWriter{job: job}
	if err = installer.Install(ctx, writer); err != nil {
		writer.fail()
		return
	}
	job.step("pairing")
	result := a.finishFreshCollector(ctx, job, fresh)
	if result.Code != "OK" {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectorLoginTimeout)
		defer cancel()
		job.finish(Result{}, result.Code, installer.Rollback(cleanup) == nil)
		return
	}
	if err := installer.Finish(ctx); err != nil {
		retry, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectorLoginTimeout)
		defer cancel()
		if err := installer.Finish(retry); err != nil {
			job.finish(result, "COMMIT_RECEIPT_FAILED", false)
			return
		}
	}
	job.finish(result, "OK", false)
}

func (a *App) finishFreshCollector(ctx context.Context, job *collectorInstallJob, fresh freshCollector) Result {
	if fresh.req.Action == "migrate" {
		return a.finishCompanyMigration(ctx, fresh)
	}
	job.step("admin")
	created := fresh.client.InitializeCollector(ctx, ipc.CollectorAdminSetup{
		Admin: fresh.req.Admin, Password: fresh.req.AdminPassword, Company: fresh.req.Company,
	})
	fresh.client.CloseCollectorRelay()
	login := fresh.client.Call(ctx, ipc.Request{
		Op: "access.login", Name: fresh.req.Admin, Password: fresh.req.AdminPassword, Remember: true,
	})
	if login.Code != "OK" || login.Data == nil || !login.Data.Authenticated {
		return Result{Code: string(login.Code)}
	}
	view := a.acceptFreshCollector(fresh, accountResult(login))
	if created.Data != nil {
		view.Recovery = created.Data.Recovery
	}
	if view.Code == "OK" {
		a.mu.Lock()
		a.recovery = view.Recovery
		a.recoveryInstance, a.recoveryProfile, a.recoveryActivation = view.Instance, view.Profile, view.Activation
		a.recoveryGeneration++
		a.mu.Unlock()
	}
	return view
}

func (a *App) acceptFreshCollector(fresh freshCollector, view Result) Result {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	return a.acceptFreshCollectorLocked(fresh, view)
}

func (a *App) acceptFreshCollectorLocked(fresh freshCollector, view Result) Result {
	c := a.collector
	next := c.withSite(fresh.id, fresh.server, view)
	next.ActiveCollector, next.SelectedCompany = fresh.id, view.Profile
	next.Host, next.OnServer = fresh.server.Host, true
	if err := c.saveSite(next); err != nil {
		return Result{Code: "SERVICE_UNAVAILABLE"}
	}
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.closeCollectorHealth()
	c.remote, c.detached, a.client = fresh.client, nil, fresh.client
	view.CollectorHost = fresh.server.Host
	view.CollectorWorkflows = true
	c.addCompanyAccess(&view)
	return view
}
