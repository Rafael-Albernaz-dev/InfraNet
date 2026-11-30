package presentation

import (
	"context"
	"path/filepath"
	"time"

	"infradesktop/internal/adapters/ipc"
)

type CollectorStatusView struct {
	MachineName    string `json:"machine_name"`
	EquipmentCount int    `json:"equipment_count"`
	CollectionAge  int64  `json:"collection_age"`
	Code           string `json:"code"`
	Host           string `json:"host"`
	Selected       bool   `json:"selected"`
	Connected      bool   `json:"connected"`
	MigrationOpen  bool   `json:"migration_open"`
	LastResponse   string `json:"last_response"`
	MigratedAt     string `json:"migrated_at"`
	Version        string `json:"version"`
}

type collectorConfiguration struct {
	Host       string
	MigratedAt time.Time
	OnServer   bool
}

type collectorDesktop struct {
	local, remote *ipc.AccountClient
	dir           string
	uid           uint32
	config        collectorConfiguration
	lastReply     time.Time
	version       string
	provisional   Result
	inviteReceipt string
}

func NewCollectorDesktop(local *ipc.AccountClient, dir string, uid uint32) *App {
	a := New(local)
	c := &collectorDesktop{local: local, dir: dir, uid: uid}
	a.collector = c
	if cfg, err := readCollectorConfiguration(dir); err == nil {
		c.config = cfg
		if cfg.Host != "" {
			// ignored: invalid persisted endpoints are reported as disconnected in settings.
			c.remote, _ = c.remoteClient(cfg.Host, filepath.Join(dir, "collector_ed25519"))
		}
		if cfg.OnServer && c.remote != nil {
			a.client = c.remote
		}
	}
	return a
}

func (a *App) CollectorStatus() CollectorStatusView {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	if c == nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	return c.status(a.ctx)
}

func (c *collectorDesktop) status(ctx context.Context) CollectorStatusView {
	out := CollectorStatusView{Code: "OK", Host: c.config.Host, Selected: c.config.OnServer, CollectionAge: -1}
	if !c.config.MigratedAt.IsZero() {
		out.MigratedAt = c.config.MigratedAt.Format(time.RFC3339)
	}
	if c.remote != nil {
		r := c.remote.Call(ctx, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
		out.Connected = r.Code == "OK" && r.Data != nil && r.Data.Collector != nil
		if out.Connected {
			c.lastReply, c.version = time.Now(), r.Data.ProductVersion
			out.MigrationOpen = r.Data.Collector.Empty && !c.config.OnServer
			out.EquipmentCount, out.CollectionAge = r.Data.Collector.EquipmentCount, r.Data.Collector.CollectionAge
			out.MachineName = r.Data.Collector.MachineName
		}
	}
	if !c.lastReply.IsZero() {
		out.LastResponse = c.lastReply.Format(time.RFC3339)
	}
	out.Version = c.version
	return out
}

func (a *App) CollectorConfigure(host string, useServer bool) CollectorStatusView {
	a.mu.Lock()
	defer a.mu.Unlock()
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
	r := remote.Call(a.ctx, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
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
	c.remote, c.config = remote, next
	if active {
		a.client = remote
	}
	return c.status(a.ctx)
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
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	if c == nil || c.remote == nil || c.config.OnServer {
		return CollectorStatusView{Code: "INVALID_REQUEST"}
	}
	if code := c.pause(a.ctx, true); code != "OK" {
		return CollectorStatusView{Code: code}
	}
	r := ipc.ImportCollector(a.ctx, c.local, c.remote)
	if r.Code != "OK" {
		return a.collectorMigrationFailed(c, string(r.Code))
	}
	next := c.config
	next.OnServer, next.MigratedAt = true, time.Now()
	if err := saveCollectorConfiguration(c.dir, next); err != nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
	}
	c.config = next
	c.remote.CloseCollectorRelay()
	a.client = c.remote
	return c.status(a.ctx)
}

func (a *App) collectorMigrationFailed(c *collectorDesktop, code string) CollectorStatusView {
	c.remote.CloseCollectorRelay()
	status := c.status(a.ctx)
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
	if a.collector != nil && a.collector.config.OnServer {
		v.CollectorHost = a.collector.config.Host
		if q.Op == "access.logout" || (q.Op == "access.bootstrap" && !v.Authenticated) {
			a.collector.inviteReceipt = ""
		}
		// The password change route only leaves pre-login after a successful change.
		if q.Op == "access.bootstrap" && a.collector.provisional.Name != "" {
			return a.collector.provisional
		}
		if v.MustChangePassword {
			a.collector.provisional = v
		}
		if (q.Op == "access.change-password" || q.Op == "access.finish-provisional") && r.Code == "OK" {
			a.collector.provisional = Result{}
		}
	}
	return v
}

func (a *App) CollectorTest(host string) CollectorStatusView {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	if c == nil {
		return CollectorStatusView{Code: "SERVICE_UNAVAILABLE"}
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
	defer remote.CloseCollectorRelay()
	r := remote.Call(a.ctx, ipc.Request{Op: "collector.status", Collector: &ipc.CollectorInput{}})
	return CollectorStatusView{Code: string(r.Code), Host: host, Connected: r.Code == "OK"}
}
