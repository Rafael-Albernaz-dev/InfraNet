package presentation

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"infradesktop/internal/adapters/ipc"
)

type CollectorStatusView struct {
	MachineName     string `json:"machine_name"`
	EquipmentCount  int    `json:"equipment_count"`
	CollectionAge   int64  `json:"collection_age"`
	Code            string `json:"code"`
	Host            string `json:"host"`
	Selected        bool   `json:"selected"`
	Connected       bool   `json:"connected"`
	MigrationOpen   bool   `json:"migration_open"`
	LastResponse    string `json:"last_response"`
	MigratedAt      string `json:"migrated_at"`
	Version         string `json:"version"`
	Fingerprint     string `json:"fingerprint,omitempty"`
	CompanyName     string `json:"company_name,omitempty"`
	Port            uint16 `json:"port,omitempty"`
	OtherCompanies  int    `json:"other_companies"`
	UpdateAvailable bool   `json:"update_available"`
}

type collectorConfiguration = ipc.CollectorConfiguration

type collectorDesktop struct {
	local, remote      *ipc.AccountClient
	dir                string
	uid                uint32
	config             collectorConfiguration
	health             *collectorHealthLane
	contact            atomic.Pointer[collectorHealthLane]
	lastReply          time.Time
	version            string
	provisional        Result
	inviteReceipt      string
	detached           *Result
	loginResults       map[string]collectorLoginResult
	legacyChecked      bool
	localCompanies     []ipcCompany
	localAuthenticated bool
	nextLogoutRetry    time.Time
	install            collectorInstallJob
}

func NewCollectorDesktop(local *ipc.AccountClient, dir string, uid uint32) *App {
	a := New(local)
	c := &collectorDesktop{local: local, dir: dir, uid: uid}
	a.collector = c
	removeExpiredPairingStages(dir, uid, time.Now())
	if cfg, err := ipc.ReadCollectorConfiguration(dir, uid); err == nil {
		c.config = cfg
		c.localCompanies = cfg.LocalCompanies
		if cfg.Host != "" {
			// ignored: invalid persisted endpoints are reported as disconnected in settings.
			c.remote, _ = c.selectedClient()
		}
		if cfg.OnServer && c.remote != nil {
			a.client = c.remote
		}
	}
	return a
}

func (c *collectorDesktop) selectedClient() (*ipc.AccountClient, error) {
	endpoint, grant, err := ipc.DesktopCollectorTarget(c.config, c.dir)
	if err != nil {
		return nil, err
	}
	return ipc.NewCollectorAccountClient(endpoint, grant, c.uid)
}

func (a *App) collectorStatusLocked(c *collectorDesktop) CollectorStatusView {
	out := c.statusView()
	if c.remote != nil {
		r := a.callOnClientLocked(a.ctx, c.remote, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
		c.applyCollectorHealth(&out, r)
	}
	return out
}

func (c *collectorDesktop) statusView() CollectorStatusView {
	out := CollectorStatusView{Code: "OK", Host: c.config.Host, Selected: c.config.OnServer, CollectionAge: -1}
	if site, ok := c.config.Servers[c.config.ActiveCollector]; ok {
		out.Fingerprint, out.Port = site.Fingerprint, site.Port
		out.CompanyName = c.config.Companies[c.config.SelectedCompany].Name
		for company, entry := range c.config.Companies {
			if company != c.config.SelectedCompany && entry.Collector == c.config.ActiveCollector {
				out.OtherCompanies++
			}
		}
	}
	if !c.config.MigratedAt.IsZero() {
		out.MigratedAt = c.config.MigratedAt.Format(time.RFC3339)
	}
	if !c.lastReply.IsZero() {
		out.LastResponse = c.lastReply.Format(time.RFC3339)
	}
	out.Version = c.version
	out.UpdateAvailable = out.Version != "" && collectorBuildNewer(out.Version)
	return out
}

func (c *collectorDesktop) applyCollectorHealth(out *CollectorStatusView, r ipc.Response) {
	if r.Code != "OK" || r.Data == nil || r.Data.Collector == nil {
		return
	}
	health := r.Data.Collector
	c.lastReply, c.version = time.Now(), r.Data.ProductVersion
	out.Connected, out.LastResponse, out.Version = true, c.lastReply.Format(time.RFC3339), c.version
	out.MigrationOpen = health.Empty && !out.Selected
	out.EquipmentCount, out.CollectionAge, out.MachineName = health.EquipmentCount, health.CollectionAge, health.MachineName
	out.UpdateAvailable = collectorBuildNewer(out.Version)
}

func collectorBuildNewer(remote string) bool {
	current, currentOK := parseCollectorVersion(ipc.ProductVersion)
	target, targetOK := parseCollectorVersion(remote)
	return currentOK && targetOK && slices.Compare(current[:], target[:]) > 0
}

func parseCollectorVersion(version string) ([3]int, bool) {
	var components [3]int
	parts := strings.Split(version, ".")
	if len(parts) != len(components) {
		return components, false
	}
	for i, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return components, false
		}
		components[i] = number
	}
	return components, true
}

func (a *App) CollectorConfigure(host string, useServer bool) CollectorStatusView {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	c := a.collector
	if c == nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	if !useServer {
		return a.returnLocal(c)
	}
	// ignored: configuring the connection needs the local identity path only.
	key, _, err := collectorMachineKey(c.dir)
	if err != nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	remote, err := c.remoteClient(host, key)
	if err != nil {
		return CollectorStatusView{Code: "INVALID_REQUEST"}
	}
	r := a.callOnClientLocked(a.ctx, remote, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
	if r.Code != "OK" || r.Data == nil || r.Data.Collector == nil {
		remote.CloseCollectorRelay()
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	return a.saveCollectorEndpoint(c, remote, host, !r.Data.Collector.Empty)
}

func (a *App) saveCollectorEndpoint(c *collectorDesktop, remote *ipc.AccountClient, host string, active bool) CollectorStatusView {
	next := collectorConfiguration{Host: host, OnServer: active, MigratedAt: c.config.MigratedAt}
	if host != c.config.Host {
		next.MigratedAt = time.Time{}
	}
	if active && a.client == c.local {
		if code := c.pause(a.ctx, true); code != "OK" {
			remote.CloseCollectorRelay()
			return CollectorStatusView{Code: code}
		}
	}
	if err := saveCollectorConfiguration(c.dir, next); err != nil {
		remote.CloseCollectorRelay()
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.closeCollectorHealth()
	c.remote, c.config = remote, next
	if active {
		a.client = remote
	}
	return a.collectorStatusLocked(c)
}

func (a *App) returnLocal(c *collectorDesktop) CollectorStatusView {
	if c.config.OnServer && c.localHasCollectorData(a.ctx) {
		if code := c.pause(a.ctx, false); code != "OK" {
			return CollectorStatusView{Code: code}
		}
	}
	next := collectorConfiguration{}
	if err := saveCollectorConfiguration(c.dir, next); err != nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	if c.remote != nil {
		c.remote.CloseCollectorRelay()
	}
	c.closeCollectorHealth()
	c.remote, c.config = nil, next
	a.client = c.local
	return CollectorStatusView{Code: "OK"}
}

func (c *collectorDesktop) localHasCollectorData(ctx context.Context) bool {
	r := c.local.Call(ctx, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
	return r.Code != "OK" || r.Data == nil || r.Data.Collector == nil || !r.Data.Collector.Empty
}

func (c *collectorDesktop) pause(ctx context.Context, paused bool) string {
	return string(c.local.Call(ctx, ipc.Request{Op: "collector.pause-local", Collector: &ipc.CollectorInput{Paused: paused}}).Code)
}

func (a *App) CollectorMigrate() CollectorStatusView {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.beginCompanyTransitionLocked()()
	c := a.collector
	if c == nil || c.remote == nil || c.config.OnServer {
		return CollectorStatusView{Code: "INVALID_REQUEST"}
	}
	if code := c.pause(a.ctx, true); code != "OK" {
		return CollectorStatusView{Code: code}
	}
	ctx, local, remote := a.ctx, c.local, c.remote
	r := withoutAppLock(a, func() ipcResponse { return ipc.ImportCollector(ctx, local, remote) })
	if r.Code != "OK" {
		return a.collectorMigrationFailed(c, string(r.Code))
	}
	next := c.config
	next.OnServer, next.MigratedAt = true, time.Now()
	if err := saveCollectorConfiguration(c.dir, next); err != nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	c.config = next
	c.closeCollectorHealth()
	c.remote.CloseCollectorRelay()
	a.client = c.remote
	return a.collectorStatusLocked(c)
}

func (a *App) collectorMigrationFailed(c *collectorDesktop, code string) CollectorStatusView {
	c.remote.CloseCollectorRelay()
	status := a.collectorStatusLocked(c)
	if status.Connected && status.MigrationOpen {
		if unpause := c.pause(a.ctx, false); unpause != "OK" {
			code = unpause
		}
	}
	status.Code = code
	return status
}

func applyCollectorAccount(v *Result, r ipc.Response) {
	if r.Data.CollectorAccess != nil {
		v.CollectorRole = r.Data.CollectorAccess.Role
		v.MustChangePassword = r.Data.CollectorAccess.MustChangePassword
	}
}

func (a *App) collectorAccountResult(q ipc.Request, r ipc.Response) Result {
	v := accountResult(r)
	c := a.collector
	if c == nil {
		return v
	}
	v.CollectorWorkflows = true
	v.PendingCollectorLogouts = len(c.config.LogoutPending)
	if len(c.config.Servers) > 0 {
		if q.Op == "access.bootstrap" && !v.Authenticated && !c.config.OnServer {
			v.LoginChoices = c.loginChoices(!v.Setup)
		}
		v.Setup = false
	}
	if v.Authenticated {
		a.recordAuthenticatedCompanies(c, &v)
		c.trackCollectorContact(a.ctx)
		v.OpenCompany = q.Op == "access.bootstrap" && v.Profile != "" && c.config.SelectedCompany == v.Profile
	}
	if c.config.OnServer {
		return c.applyCollectorSession(q.Op, v)
	}
	return v
}

func (c *collectorDesktop) applyCollectorSession(op string, view Result) Result {
	view.CollectorHost = c.config.Host
	if op == "access.logout" || (op == "access.bootstrap" && !view.Authenticated) {
		c.inviteReceipt = ""
	}
	// The password change route only leaves pre-login after a successful change.
	if op == "access.bootstrap" && c.provisional.Name != "" {
		return c.provisional
	}
	if view.MustChangePassword {
		c.provisional = view
	}
	if (op == "access.change-password" || op == "access.finish-provisional") && view.Code == "OK" {
		c.provisional = Result{}
	}
	return view
}

func (a *App) recordAuthenticatedCompanies(c *collectorDesktop, view *Result) {
	if c.config.OnServer && c.config.ActiveCollector == "" && !c.legacyChecked && view.Name != "" {
		c.legacyChecked = true
		// ignored: a failed migration leaves the original transport and credentials intact.
		_ = a.migrateLegacySite(c, a.ctx, *view)
	}
	if id := c.config.ActiveCollector; id != "" {
		next := c.withSite(id, c.config.Servers[id], *view)
		next.SelectedCompany = view.Profile
		if !sameCollectorCompanies(c.config, next) {
			// ignored: the previous registry remains usable if the metadata update fails.
			_ = c.saveSite(next)
		}
	} else if !c.config.OnServer {
		c.recordLocalCompanies(view.Companies)
	}
	c.addCompanyAccess(view)
}

func (a *App) CollectorTest(host string) CollectorStatusView {
	a.mu.Lock()
	c := a.collector
	if c == nil {
		a.mu.Unlock()
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	if c.config.ActiveCollector != "" {
		if host != c.config.Host {
			a.mu.Unlock()
			return CollectorStatusView{Code: "INVALID_REQUEST"}
		}
		return a.readCollectorHealthLocked()
	}
	ctx := a.ctx
	// ignored: configuring the connection needs the local identity path only.
	key, _, err := collectorMachineKey(c.dir)
	if err != nil {
		a.mu.Unlock()
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	remote, err := c.remoteClient(host, key)
	a.mu.Unlock()
	if err != nil {
		return CollectorStatusView{Code: "INVALID_REQUEST"}
	}
	defer remote.CloseCollectorRelay()
	r := remote.Call(ctx, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
	return CollectorStatusView{Code: string(r.Code), Host: host, Connected: r.Code == "OK"}
}

func (c *collectorDesktop) recordLocalCompanies(companies []ipcCompany) {
	c.localAuthenticated = true
	c.localCompanies = companies
	if len(c.config.Servers) == 0 || slices.Equal(c.config.LocalCompanies, companies) {
		return
	}
	next := c.config
	next.LocalCompanies = slices.Clone(companies)
	// ignored: a catalog write failure leaves the current local inventory usable.
	_ = c.saveSite(next)
}
