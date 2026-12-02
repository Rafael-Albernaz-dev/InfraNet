// Package presentation exposes narrow use-case bindings, never generic IO or tokens.
package presentation

import (
	"context"
	"strings"
	"sync"

	"infradesktop/internal/adapters/ctxlock"
)

type Result struct {
	PendingCollectorLogouts int                      `json:"pending_collector_logouts,omitempty"`
	LoginChoices            []ipcCompany             `json:"login_choices,omitempty"`
	OpenCompany             bool                     `json:"open_company,omitempty"`
	CollectorWorkflows      bool                     `json:"collector_workflows,omitempty"`
	CompanyAccess           map[string]CompanyAccess `json:"company_access,omitempty"`
	CollectorHost           string                   `json:"collector_host,omitempty"`
	CollectorRole           string                   `json:"collector_role,omitempty"`
	MustChangePassword      bool                     `json:"must_change_password,omitempty"`
	Columns                 []string                 `json:"columns,omitempty"`
	Code                    string                   `json:"code"`
	ErrorReason             string                   `json:"error_reason,omitempty"`
	RequestID               string                   `json:"request_id"`
	Instance                string                   `json:"instance_id"`
	Activation              string                   `json:"activation_id"`
	Profile                 string                   `json:"profile_id"`
	Heartbeat               int64                    `json:"heartbeat"`
	Setup                   bool                     `json:"setup"`
	Authenticated           bool                     `json:"authenticated"`
	Name                    string                   `json:"name"`
	Theme                   string                   `json:"theme"`
	Recovery                string                   `json:"recovery"`
	Companies               []ipcCompany             `json:"companies"`
	Brand                   *ipcBranding             `json:"brand,omitempty"`
	ProductVersion          string                   `json:"product_version"`
}

type CompanyAccess struct {
	Host   string `json:"host,omitempty"`
	Role   string `json:"role,omitempty"`
	Status string `json:"status"`
	Since  string `json:"since,omitempty"`
}
type WindowController interface {
	OpenWindow(route string) string
	SetCurrentTitle(title string)
	CloseAllSecondary()
}

type App struct {
	collector                                                       *collectorDesktop
	terminals                                                       terminalStreams
	aiDiag                                                          aiDiagJobs
	windows                                                         WindowController
	uiErrors                                                        uiErrorLog
	resetAuthorize                                                  func(context.Context, string, string) string
	resetUnixUser                                                   func() (string, error)
	ppExportFS                                                      ppFileOps
	ppGeneration, recoveryGeneration                                uint64
	ppExporting                                                     bool
	client                                                          ipcClient
	mu                                                              ctxlock.Mutex
	accountMu                                                       sync.Mutex
	ppCommandMu                                                     ctxlock.Mutex
	bindingCtx                                                      context.Context
	cancelBindings                                                  context.CancelFunc
	switchingCompany                                                bool
	ctx                                                             context.Context
	lifecycle                                                       recoveryLifecycle
	accessRecoveryPending                                           bool
	renewalRecoveryPending                                          bool
	recovery, recoveryInstance, recoveryProfile, recoveryActivation string
	clipboard                                                       func(context.Context, string) error
	saveDialog                                                      func(context.Context, saveDialogOptions) (string, error)
	openDialog                                                      func(context.Context, openDialogOptions) (string, error)
	saving                                                          bool
}

func newApp(c ipcClient) *App {
	return &App{client: c, ctx: context.Background(), clipboard: wailsClipboardSetText,
		resetAuthorize: runResetAuthorization, resetUnixUser: currentUnixUser,
		saveDialog: wailsSaveFileDialog, openDialog: wailsOpenFileDialog}
}
func AttachContext(a *App, ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ctx = ctx
	a.invalidateBindingsLocked()
}
func AttachWindowManager(a *App, w WindowController) {
	a.mu.Lock()
	a.windows = w
	a.mu.Unlock()
}
func (a *App) call(q ipcRequest) Result {
	if q.Op == "access.register" || q.Op == "access.recover" || q.Op == "access.renew-recovery" {
		if !a.lifecycle.beginEmission() {
			return Result{Code: "BUSY", Companies: []ipcCompany{}}
		}
		defer a.lifecycle.endEmission()
	}
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	defer a.syncRecoveryPending()
	switch q.Op {
	case "access.register", "access.login", "access.logout", "access.change-password",
		"access.finish-provisional", "company.select", "company.create", "access.recover",
		"access.renew-recovery", "access.ack-recovery", "access.ack-issued":
		defer a.beginCompanyTransitionLocked()()
	}
	intent, blocked := a.prepareResetVerification(q)
	if blocked != "" {
		return Result{Code: blocked, Companies: []ipcCompany{}}
	}
	if intent != nil {
		defer intent.Close()
	}
	if result, handled := a.registeredCollectorOperation(q); handled {
		return result
	}
	r := a.callClientLocked(q)
	if intent != nil && (r.Code == "OK" || r.Code == "UNAUTHENTICATED") {
		if intent.Clear() != nil {
			return Result{Code: "RESET_VERIFICATION_REQUIRED", Companies: []ipcCompany{}}
		}
	}
	a.updateRecoveryAfterCall(q, r)
	return a.collectorAccountResult(q, r)
}
func (a *App) Status() Result { return a.call(ipcRequest{Op: "access.bootstrap"}) }
func (a *App) Register(name, password string) Result {
	return a.call(ipcRequest{Op: "access.register", Name: name, Password: password})
}
func (a *App) Login(name, password string, remember bool) Result {
	return a.call(ipcRequest{Op: "access.login", Name: name, Password: password, Remember: remember})
}
func (a *App) Recover(name, code, password string) Result {
	return a.call(ipcRequest{Op: "access.recover", Name: name, Recovery: strings.ReplaceAll(code, "-", ""), Password: password})
}
func (a *App) Logout() Result {
	res := a.call(ipcRequest{Op: "access.logout"})
	if res.Code == "OK" {
		a.CloseSecondaryWindows()
	}
	return res
}
func (a *App) CreateCompany(name string) Result {
	return a.call(ipcRequest{Op: "company.create", Name: name})
}
func (a *App) SelectCompany(id string) Result {
	res := a.call(ipcRequest{Op: "company.select", Name: id})
	if res.Code == "OK" {
		a.CloseSecondaryWindows()
	}
	return res
}
func (a *App) SetTheme(theme string) Result {
	return a.call(ipcRequest{Op: "preferences.theme", Theme: theme})
}

func (a *App) ChangePassword(current, next string) Result {
	return a.call(ipcRequest{Op: "access.change-password", CurrentPassword: current, Password: next})
}
func (a *App) RenewRecovery(password string, replacePending bool) Result {
	return a.call(ipcRequest{Op: "access.renew-recovery", Password: password, Replace: replacePending})
}
func (a *App) AckRecovery() Result {
	a.accountMu.Lock()
	a.mu.Lock()
	if a.accessRecoveryPending {
		r := a.callClientLocked(ipcRequest{Op: "access.ack-issued", Recovery: a.recovery})
		if r.Code != "OK" && r.Code != "UNAUTHENTICATED" && r.Code != "PROFILE_CHANGED" {
			a.mu.Unlock()
			a.accountMu.Unlock()
			return Result{Code: string(r.Code), Companies: []ipcCompany{}}
		}
		if code := a.clearResetIntent(); code != "" {
			a.mu.Unlock()
			a.accountMu.Unlock()
			return Result{Code: code, Companies: []ipcCompany{}}
		}
		a.accessRecoveryPending = false
		a.recovery = ""
		a.recoveryGeneration++
		a.syncRecoveryPending()
		a.mu.Unlock()
		a.accountMu.Unlock()
		return Result{Code: "OK", Companies: []ipcCompany{}}
	}
	a.mu.Unlock()
	a.accountMu.Unlock()
	return a.call(ipcRequest{Op: "access.ack-recovery"})
}

// Caller holds mu; the native callback never waits on the IPC/client mutex.
func (a *App) syncRecoveryPending() {
	// Clipboard cache invalidation (including a transport restart) alone is
	// not an acknowledgement of the code still displayed by the UI.
	a.lifecycle.setPending(a.accessRecoveryPending || a.renewalRecoveryPending)
}

// CopyRecovery cannot accept arbitrary clipboard text or read clipboard contents.
func (a *App) CopyRecovery() string {
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if code := a.checkRecovery(); code != "OK" {
		return code
	}
	if e := a.clipboard(a.ctx, a.recovery); e != nil {
		return "CLIPBOARD_UNAVAILABLE"
	}
	return "OK"
}

// Caller holds mu. Pre-auth receipt grants no authenticated account access.
func (a *App) checkRecovery() string {
	if a.recovery == "" {
		return "INVALID_REQUEST"
	}
	op := "access.snapshot"
	if a.accessRecoveryPending {
		op = "access.check-issued"
	}
	q := ipcRequest{Op: op}
	if a.accessRecoveryPending {
		q.Recovery = a.recovery
	}
	r := a.callClientLocked(q)
	if r.Code != "OK" {
		if r.Code == "UNAUTHENTICATED" || r.Code == "PROFILE_CHANGED" {
			a.recovery = ""
			a.recoveryGeneration++
		}
		return string(r.Code)
	}
	d := r.Data
	if d == nil || d.Instance != a.recoveryInstance || (!a.accessRecoveryPending && (d.Profile != a.recoveryProfile || d.Activation != a.recoveryActivation)) {
		a.recovery = ""
		a.recoveryGeneration++
		return "PROFILE_CHANGED"
	}
	return "OK"
}
func (a *App) GetBrand(profile, activation string) Result {
	q := ipcRequest{Op: "company.brand-get", ExpectedProfile: profile, ExpectedActivation: activation}
	a.mu.Lock()
	generation := a.ppGeneration
	r := a.callClientLocked(q)
	a.mu.Unlock()

	// The account result can update the registry. Wait for that exclusive flow
	// only when applying the reply, while keeping status free during the read.
	a.accountMu.Lock()
	defer a.accountMu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.ppGeneration || a.switchingCompany {
		return accountResult(ipcResponse{Code: "PROFILE_CHANGED"})
	}
	defer a.syncRecoveryPending()
	a.updateRecoveryAfterCall(q, r)
	return a.collectorAccountResult(q, r)
}
func (a *App) SaveBrand(profile, activation, name, logo, accent string) Result {
	return a.call(ipcRequest{
		Op:                 "company.brand-set",
		ExpectedProfile:    profile,
		ExpectedActivation: activation,
		Brand:              &ipcBranding{Name: name, Logo: logo, Accent: accent},
	})
}
