package presentation

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/collectorssh"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
)

type CollectorInstallRequest struct {
	Host, Fingerprint, ServerUser, ServerPassword string
	Admin, AdminPassword, Company, Action         string
	Port                                          uint16
	UseAgent                                      bool
}

type CollectorServerIdentity struct {
	Code, Fingerprint, KeyType, VerificationCode, ConsoleCommand string
	Registered                                                   bool
}

type CollectorInstallProgress struct {
	Step, Code string
	Running    bool
	RolledBack bool
	Percent    int
	ElapsedMS  int64
	RestartMS  int64
	Result     Result
}

type collectorInstallJob struct {
	mu       sync.Mutex
	progress CollectorInstallProgress
	started  time.Time
}

var installHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,252}$`)
var installSteps = []string{"system", "package", "service", "vault", "relay", "pairing", "admin"}

func (a *App) CollectorServerIdentity(host string, port uint16) CollectorServerIdentity {
	addr := collectorssh.Server{Host: strings.TrimSpace(host), Port: port}
	a.mu.Lock()
	c, parent := a.collector, a.ctx
	var pinned string
	if c != nil {
		pinned = c.pinnedFingerprint(addr)
	}
	a.mu.Unlock()
	if c == nil || !validInstallServer(addr) {
		return CollectorServerIdentity{Code: "INVALID_REQUEST"}
	}
	ctx, cancel := context.WithTimeout(parent, collectorLoginTimeout)
	defer cancel()
	if pinned != "" {
		key, code := confirmedCollectorKey(ctx, addr, pinned)
		if code != "OK" {
			return CollectorServerIdentity{Code: code}
		}
		return collectorServerIdentity(key, true)
	}
	key, err := addr.HostKey(ctx)
	if err != nil {
		return CollectorServerIdentity{Code: "SERVICE_UNAVAILABLE"}
	}
	return collectorServerIdentity(key, false)
}

func validInstallServer(server collectorssh.Server) bool {
	if server.Port == 0 {
		return false
	}
	ip, err := netip.ParseAddr(server.Host)
	return (err == nil && ip.Zone() == "") || installHost.MatchString(server.Host)
}

func (a *App) CollectorBeginInstall(req CollectorInstallRequest) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector == nil || !validCollectorInstall(req) {
		return "INVALID_REQUEST"
	}
	job := &a.collector.install
	if !job.begin() {
		return "BUSY"
	}
	go a.runCollectorInstall(a.ctx, job, req)
	return "OK"
}

func validCollectorInstall(req CollectorInstallRequest) bool {
	server := collectorssh.Server{Host: req.Host, Port: req.Port}
	if !validInstallServer(server) || !strings.HasPrefix(req.Fingerprint, "SHA256:") ||
		!access.ValidName(req.ServerUser) || strings.ContainsAny(req.ServerPassword, "\r\n\x00") {
		return false
	}
	switch req.Action {
	case "update", "migrate":
		return true
	case "install":
		return access.ValidName(req.Company) && access.ValidName(req.Admin) && access.ValidPassword(req.AdminPassword)
	default:
		return false
	}
}

func (a *App) CollectorInstallProgress() CollectorInstallProgress {
	if a.collector == nil {
		return CollectorInstallProgress{Code: "SERVICE_UNAVAILABLE"}
	}
	job := &a.collector.install
	job.mu.Lock()
	defer job.mu.Unlock()
	out := job.progress
	if out.Running {
		out.ElapsedMS = time.Since(job.started).Milliseconds()
	}
	return out
}

func (a *App) CollectorAcknowledgeInstall() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector == nil {
		return "SERVICE_UNAVAILABLE"
	}
	job := &a.collector.install
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.progress.Running || job.progress.Result.Recovery == "" {
		return "INVALID_REQUEST"
	}
	job.progress.Result.Recovery = ""
	a.recovery = ""
	a.recoveryGeneration++
	return "OK"
}

func (j *collectorInstallJob) begin() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.progress.Running {
		return false
	}
	j.started = time.Now()
	j.progress = CollectorInstallProgress{Step: "system", Running: true}
	return true
}

func (j *collectorInstallJob) step(step string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if slices.Index(installSteps, step) > slices.Index(installSteps, j.progress.Step) {
		j.progress.Step, j.progress.Percent = step, 0
	}
}

func (j *collectorInstallJob) advance(step string, percent int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.progress.Running && j.progress.Step == step && percent > j.progress.Percent && percent <= 100 {
		j.progress.Percent = percent
	}
}

func (j *collectorInstallJob) stage(ctx context.Context, installer *collectorssh.Installer, public string) error {
	j.step("package")
	return installer.Stage(ctx, public, func(percent int) { j.advance("package", percent) })
}

func (j *collectorInstallJob) finish(result Result, code string, rolledBack bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.progress.Running = false
	j.progress.Code, j.progress.RolledBack, j.progress.Result = code, rolledBack, result
	if code == "OK" {
		j.progress.Percent = 100
	}
	j.progress.ElapsedMS = time.Since(j.started).Milliseconds()
}

type collectorProgressWriter struct {
	job        *collectorInstallJob
	partial    string
	remoteStep string
	rolledBack bool
	existing   bool
	restartMS  int64
}

func (w *collectorProgressWriter) Write(raw []byte) (int, error) {
	parts := strings.Split(w.partial+string(raw), "\n")
	w.partial = parts[len(parts)-1]
	if len(w.partial) > 4096 {
		w.partial = ""
	}
	for _, line := range parts[:len(parts)-1] {
		w.readLine(line)
	}
	return len(raw), nil
}

func (w *collectorProgressWriter) readLine(line string) {
	// ignored: a marker without a payload has an empty value.
	kind, value, _ := strings.Cut(line, " ")
	switch kind {
	case "COLLECTOR_EXISTS":
		w.existing = true
	case "ROLLED_BACK":
		w.rolledBack = true
	case "RESTART_MS":
		if duration, err := strconv.ParseInt(value, 10, 64); err == nil {
			w.restartMS = duration
		}
	case "STEP":
		if slices.Contains(installSteps, value) {
			w.remoteStep = value
			w.job.step(value)
		}
	case "PROGRESS":
		// ignored: a missing percentage is rejected by Atoi.
		step, raw, _ := strings.Cut(value, " ")
		if percent, err := strconv.Atoi(raw); err == nil {
			w.job.advance(step, percent)
		}
	}
}

func (w *collectorProgressWriter) fail() {
	if w.existing {
		w.job.finish(Result{}, "COLLECTOR_EXISTS", false)
		return
	}
	if w.remoteStep == "system" {
		w.job.mu.Lock()
		w.job.progress.Step, w.job.progress.Percent = "system", 66
		w.job.mu.Unlock()
	}
	w.job.finish(Result{}, "INSTALL_FAILED", w.rolledBack)
}

var _ io.Writer = (*collectorProgressWriter)(nil)

func (a *App) runCollectorInstall(parent context.Context, job *collectorInstallJob, req CollectorInstallRequest) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	if req.Action == "update" && !a.canUpdateCollector(ctx, req) {
		job.finish(Result{}, "DENIED", false)
		return
	}
	addr := collectorssh.Server{Host: req.Host, Port: req.Port}
	a.mu.Lock()
	allowed := a.collector.acceptsHostFingerprint(addr, req.Fingerprint)
	a.mu.Unlock()
	if !allowed {
		job.finish(Result{}, "TRUST_CHANGED", false)
		return
	}
	key, code := confirmedCollectorKey(ctx, addr, req.Fingerprint)
	if code != "OK" {
		job.finish(Result{}, code, false)
		return
	}
	job.advance("system", 33)
	installer, err := addr.Installer(ctx, key, collectorssh.Credentials{
		User: req.ServerUser, Password: req.ServerPassword, UseAgent: req.UseAgent,
	})
	req.ServerPassword = ""
	if err != nil {
		job.finish(Result{}, "COLLECTOR_SSH_AUTH_FAILED", false)
		return
	}
	defer closeCollectorInstaller(installer)
	job.advance("system", 66)
	existing, err := installer.Existing(ctx)
	if err != nil {
		job.finish(Result{}, "SERVICE_UNAVAILABLE", false)
		return
	}
	if req.Action == "update" {
		a.updateCollector(ctx, job, installer, existing)
		return
	}
	a.installFreshCollector(ctx, job, installer, req, key)
}

func confirmedCollectorKey(ctx context.Context, addr collectorssh.Server, fingerprint string) (ssh.PublicKey, string) {
	ctx, cancel := context.WithTimeout(ctx, collectorLoginTimeout)
	defer cancel()
	key, err := addr.HostKeyByFingerprint(ctx, fingerprint)
	if errors.Is(err, collectorssh.ErrHostKeyChanged) {
		return nil, "TRUST_CHANGED"
	}
	if err != nil {
		return nil, "SERVICE_UNAVAILABLE"
	}
	return key, "OK"
}

func closeCollectorInstaller(installer *collectorssh.Installer) {
	ctx, cancel := context.WithTimeout(context.Background(), collectorLoginTimeout)
	defer cancel()
	// ignored: transport and private staging are released best effort after the recorded result.
	_ = installer.Close(ctx)
}

func (a *App) canUpdateCollector(ctx context.Context, req CollectorInstallRequest) bool {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.collector
	site := c.config.Servers[c.config.ActiveCollector]
	if c.remote == nil || site.Host != req.Host || site.Port != req.Port || site.Fingerprint != req.Fingerprint {
		return false
	}
	view := accountResult(a.callOnClientLocked(ctx, c.remote, ipc.Request{Op: "access.bootstrap"}))
	return view.Authenticated && view.CollectorRole == string(access.RoleAdmin)
}

func (a *App) updateCollector(ctx context.Context, job *collectorInstallJob, installer *collectorssh.Installer, existing bool) {
	if !existing {
		job.finish(Result{}, "SERVICE_UNAVAILABLE", false)
		return
	}
	if err := job.stage(ctx, installer, ""); err != nil {
		job.finish(Result{}, "PACKAGE_FAILED", false)
		return
	}
	writer := &collectorProgressWriter{job: job}
	if err := installer.Update(ctx, writer); err != nil {
		writer.fail()
		return
	}
	a.mu.Lock()
	if a.collector.remote != nil {
		a.collector.closeCollectorHealth()
		a.collector.remote.CloseCollectorRelay()
	}
	a.mu.Unlock()
	job.mu.Lock()
	job.progress.RestartMS = writer.restartMS
	job.mu.Unlock()
	job.finish(Result{}, "OK", false)
}
