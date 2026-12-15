package presentation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

type AIStatusResult struct {
	Code     string                  `json:"code"`
	CLIs     []aidiag.ProviderStatus `json:"clis"`
	Settings aidiag.BindingSettings  `json:"settings"`
	Tools    []string                `json:"tools"`
	MCPReady bool                    `json:"mcp_ready"`
}

type AICitedEvent struct {
	Label    string `json:"label"`
	DeviceID string `json:"device_id,omitempty"`
}

type AIAskJob struct {
	HistoryPending bool           `json:"history_pending,omitempty"`
	HistoryError   string         `json:"history_error,omitempty"`
	ID             string         `json:"id"`
	State          string         `json:"state"`
	Provider       string         `json:"provider"`
	ProviderLbl    string         `json:"provider_label"`
	Scope          string         `json:"scope"`
	Question       string         `json:"question"`
	Answer         string         `json:"answer,omitempty"`
	CitedEvents    []AICitedEvent `json:"cited_events,omitempty"`
	WhatRead       string         `json:"what_read,omitempty"`
	ElapsedSec     int            `json:"elapsed_sec"`
	Model          string         `json:"model,omitempty"`
	Effort         string         `json:"effort,omitempty"`
	TimeoutSec     int            `json:"timeout_sec"`
	Steps          []AIAskStep    `json:"steps,omitempty"`
	Thought        string         `json:"thought,omitempty"`
	CompletedAt    string         `json:"completed_at,omitempty"`
	Error          string         `json:"error,omitempty"`
}

type AIAskResult struct {
	Code string    `json:"code"`
	Job  *AIAskJob `json:"job,omitempty"`
}

type AIHistoryItem struct {
	ID          string   `json:"id"`
	When        string   `json:"when"`
	Who         string   `json:"who"`
	AI          string   `json:"ai"`
	Provider    string   `json:"provider,omitempty"`
	ProviderLbl string   `json:"provider_label,omitempty"`
	Model       string   `json:"model,omitempty"`
	Effort      string   `json:"effort,omitempty"`
	Scope       string   `json:"scope"`
	Question    string   `json:"question"`
	Answer      string   `json:"answer,omitempty"`
	Steps       []string `json:"steps,omitempty"`
	WhatRead    string   `json:"what_read"`
	Duration    string   `json:"duration"`
	ElapsedSec  int      `json:"elapsed_sec,omitempty"`
	Status      string   `json:"status"`
	Result      string   `json:"result"`
	OccurredAt  string   `json:"occurred_at"`
}

type AIHistoryResult struct {
	Error string          `json:"error,omitempty"`
	Code  string          `json:"code"`
	Items []AIHistoryItem `json:"items"`
}

type aiRunningJob struct {
	profile, activation string
	completed           time.Time
	job                 AIAskJob
	started             time.Time
	cancel              context.CancelFunc
}

type aiDiagJobs struct {
	mu          sync.Mutex
	jobs        map[string]*aiRunningJob
	stateDir    string
	mcpBin      string
	reader      domaidiag.NetworkReader
	preparation aidiag.PreparationCache
	settingsMu  sync.Mutex
	tests       map[string]*aiBindingTest
}

type aiExecContext struct {
	session    domaidiag.SessionContext
	activation string
	initial    AIAskJob
}

func (a *App) aiStateRoot() string {
	a.aiDiag.mu.Lock()
	custom := a.aiDiag.stateDir
	a.aiDiag.mu.Unlock()
	if custom != "" {
		return custom
	}
	if p := os.Getenv("INFRADESKTOP_CLIENT_STATE"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "/invalid-client-state"
	}
	return filepath.Join(home, ".local/state/infradesktop")
}

func (a *App) aiDiagStore(profile, activation string) *aidiag.IPCDiagStore {
	return aidiag.NewIPCDiagStoreWithCaller(
		func(ctx context.Context, op string, in *ipc.AIDiagInput) (*ipc.AIDiagView, foundation.Code) {
			return a.callLocalAIDiag(ctx, ipc.Request{
				Op: op, ExpectedProfile: profile, ExpectedActivation: activation, AIDiag: in,
			})
		},
	)
}

func (a *App) callLocalAIDiag(ctx context.Context, req ipc.Request) (*ipc.AIDiagView, foundation.Code) {
	client, remote := a.localAIClients()
	if client == nil {
		return nil, foundation.Unavailable
	}
	var res ipc.Response
	if account, ok := client.(*ipc.AccountClient); ok && remote != nil && ipc.CollectorAuditOperation(req.Op) {
		res = account.LocalCollectorAudit(ctx, remote, req)
	} else {
		if account, ok := client.(*ipc.AccountClient); ok {
			profile, activation, code := account.AIDiagnosticLocalScope(ctx)
			if code != foundation.OK {
				return nil, code
			}
			if ipc.CollectorAuditOperation(req.Op) && (req.ExpectedProfile != profile || req.ExpectedActivation != activation) {
				return nil, foundation.ProfileChanged
			}
			req.ExpectedProfile, req.ExpectedActivation = profile, activation
		}
		res = client.Call(ctx, req)
	}
	if res.Code != foundation.OK {
		return nil, res.Code
	}
	if res.Data == nil || res.Data.AIDiag == nil {
		return nil, foundation.Unavailable
	}
	return res.Data.AIDiag, foundation.OK
}

func (a *App) localAIClients() (ipcClient, *ipc.AccountClient) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.collector != nil && a.collector.local != nil {
		if a.collector.config.OnServer && a.client == a.collector.remote {
			return a.collector.local, a.collector.remote
		}
		return a.collector.local, nil
	}
	return a.client, nil
}

func (a *App) aiNetworkReader(companyID string) (domaidiag.NetworkReader, func()) {
	a.aiDiag.mu.Lock()
	custom := a.aiDiag.reader
	a.aiDiag.mu.Unlock()
	if custom != nil {
		return custom, func() {}
	}
	runtimeDir := os.Getenv("INFRADESKTOP_RUNTIME")
	sessionDir := os.Getenv("XDG_RUNTIME_DIR")
	stateDir := a.aiStateRoot()
	uid := uint32(os.Getuid())
	reader := aidiag.NewScopedIPCReader(ipc.NewAIDiagnosticClient(runtimeDir, sessionDir, stateDir, uid, companyID))
	return reader, reader.Close
}

func (a *App) AIStatus() AIStatusResult {
	settings, err := a.loadAIBindings()
	code := "OK"
	if err != nil {
		code = "UNAVAILABLE"
	}
	// ignored: only availability of the installed MCP executable is reported.
	_, mcpErr := a.resolveProductMCPBin()
	return AIStatusResult{
		Code: code, CLIs: aidiag.DetectLocalCLIs(nil, nil), Settings: settings,
		Tools: aidiag.ProductToolNames(), MCPReady: mcpErr == nil,
	}
}

type AIQuestionInput struct {
	Profile    string `json:"profile"`
	Activation string `json:"activation"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	Effort     string `json:"effort"`
	Scope      string `json:"scope"`
	Question   string `json:"question"`
}

func (a *App) AIAskStart(input AIQuestionInput) AIAskResult {
	st := a.Status()
	if st.Code != "OK" || !st.Authenticated || input.Profile == "" || st.Profile != input.Profile {
		return AIAskResult{Code: "UNAUTHENTICATED"}
	}
	if input.Activation != "" && input.Activation != st.Activation {
		return AIAskResult{Code: "PROFILE_CHANGED"}
	}
	prov, ok := domaidiag.NormalizeProvider(input.Provider)
	if !ok || strings.TrimSpace(input.Question) == "" {
		return AIAskResult{Code: "INVALID_REQUEST"}
	}
	settings, err := a.loadAIBindings()
	if err != nil {
		return AIAskResult{Code: "UNAVAILABLE"}
	}
	binding, linked := settings.Providers[prov]
	if !linked {
		return AIAskResult{Code: "AI_NOT_LINKED"}
	}
	return a.startAIJob(input, st, binding, settings.TimeoutSec)
}

func (a *App) startAIJob(input AIQuestionInput, st Result, binding aidiag.ProviderBinding, timeout int) AIAskResult {
	model := strings.TrimSpace(input.Model)
	if model == "" {
		model = binding.Model
	}
	effort := input.Effort
	if !aidiag.ValidEffort(effort) {
		effort = binding.Effort
	}
	scope := strings.TrimSpace(input.Scope)
	if scope == "" {
		scope = "Toda a empresa"
	}
	a.mu.Lock()
	runCtx, cancel := context.WithCancel(a.bindingContextLocked())
	a.mu.Unlock()
	initial := AIAskJob{
		ID: uuid.NewString(), State: "RUNNING", Provider: string(binding.Provider),
		ProviderLbl: bindingProviderDisplayName(binding.Provider), Scope: scope, Question: strings.TrimSpace(input.Question),
		Model: model, Effort: effort, TimeoutSec: timeout,
	}
	a.putAIJob(initial.ID, &aiRunningJob{
		job: initial, cancel: cancel, started: time.Now(), profile: st.Profile, activation: st.Activation,
	})
	execCtx := aiExecContext{
		initial: initial, activation: st.Activation, session: sessionFromStatus(st, input.Profile),
	}
	go a.runAIJob(runCtx, cancel, execCtx)
	return AIAskResult{Code: "OK", Job: &initial}
}

func (a *App) runAIJob(ctx context.Context, cancel context.CancelFunc, ec aiExecContext) {
	defer cancel()
	started := time.Now()
	mcpBin, err := a.resolveProductMCPBin()
	if err != nil {
		mcpBin = "/nonexistent/infranet-ai-mcp"
	}
	diagStore := a.aiDiagStore(ec.session.CompanyID, ec.activation)
	reader, closeReader := a.aiNetworkReader(ec.session.CompanyID)
	defer closeReader()

	job := ec.initial
	provider := domaidiag.Provider(job.Provider)
	progress := func(p aidiag.Progress) { a.updateAIProgress(job.ID, p) }
	mcp := &aidiag.MCPServerConfig{
		AuditFailure: a.auditFailure(job.ID, "Não foi possível gravar uma leitura da IA"),
		Audit:        diagStore, Limiter: diagStore, Reader: reader,
		Provider: provider, Model: job.Model, QueryID: job.ID, ExpectedCompanyID: ec.session.CompanyID,
		Session: func(context.Context) domaidiag.SessionContext { return ec.session },
	}
	connector := aidiag.NewCLIConnector(nil, diagStore)
	resp, err := connector.Ask(ctx, aidiag.AskRequest{
		AuditFailure: a.auditFailure(job.ID, "Não foi possível gravar a pergunta"),
		QueryID:      job.ID, Provider: provider, Model: job.Model, Effort: job.Effort,
		ScopeLabel: job.Scope, Question: job.Question, Session: ec.session, Reader: reader,
		MCPBinary: mcpBin, MCP: mcp, Progress: progress, Cache: &a.aiDiag.preparation,
		Timeout: time.Duration(job.TimeoutSec) * time.Second,
	})
	elapsed := max(1, int(time.Since(started).Seconds()))
	readCtx, endRead := context.WithTimeout(context.Background(), time.Second)
	defer endRead()
	whatRead := summarizeQueryReads(readCtx, diagStore, ec.session.CompanyID, job.ID)
	if ctx.Err() != nil {
		a.AIAskCancel(job.ID)
	}
	a.finishAIJob(job.ID, resp, err, elapsed, whatRead)
}

func (a *App) finishAIJob(jobID string, resp *aidiag.AskResponse, err error, elapsed int, whatRead string) {
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	entry := a.aiDiag.jobs[jobID]
	if entry == nil {
		return
	}
	entry.job.ElapsedSec = elapsed
	entry.job.HistoryPending = false
	entry.completed = time.Now()
	entry.job.CompletedAt = entry.completed.Format("15:04")
	entry.job.WhatRead = whatRead
	if entry.job.State == "CANCELLED" {
		return
	}
	if err != nil {
		entry.job.State = "FAILED"
		entry.job.Error = err.Error()
		return
	}
	entry.job.State = "SUCCEEDED"
	entry.job.Answer = resp.Answer
}

func (a *App) AIAskStatus(jobID string) AIAskResult {
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	entry := a.aiDiag.jobs[jobID]
	if entry == nil {
		return AIAskResult{Code: "INVALID_REQUEST"}
	}
	return AIAskResult{Code: "OK", Job: copyAIJob(entry)}
}

func (a *App) AIAskCancel(jobID string) AIAskResult {
	a.aiDiag.mu.Lock()
	entry := a.aiDiag.jobs[jobID]
	if entry == nil {
		a.aiDiag.mu.Unlock()
		return AIAskResult{Code: "INVALID_REQUEST"}
	}
	if entry.job.State != "RUNNING" {
		cp := copyAIJob(entry)
		a.aiDiag.mu.Unlock()
		return AIAskResult{Code: "OK", Job: cp}
	}
	entry.job.State = "CANCELLED"
	entry.job.HistoryPending = true
	entry.job.Error = "Consulta cancelada pelo usuário."
	cancel := entry.cancel
	cp := copyAIJob(entry)
	a.aiDiag.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return AIAskResult{Code: "OK", Job: cp}
}

func (a *App) putAIJob(id string, entry *aiRunningJob) {
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	if a.aiDiag.jobs == nil {
		a.aiDiag.jobs = map[string]*aiRunningJob{}
	}
	a.aiDiag.jobs[id] = entry
}

func sessionFromStatus(st Result, profile string) domaidiag.SessionContext {
	role := access.RoleAdmin
	if st.CollectorRole == string(access.RoleTechnician) {
		role = access.RoleTechnician
	}
	return domaidiag.SessionContext{
		Authenticated: true, UserName: st.Name, Role: role, CompanyID: profile, LocalPC: true,
	}
}

func bindingProviderDisplayName(provider domaidiag.Provider) string {
	if provider == domaidiag.ProviderClaude {
		return "Claude Code"
	}
	return providerDisplayName(provider)
}

func providerDisplayName(p domaidiag.Provider) string {
	switch p {
	case domaidiag.ProviderClaude:
		return "Claude"
	case domaidiag.ProviderCodex:
		return "Codex"
	case domaidiag.ProviderAgy:
		return "Gemini (agy)"
	default:
		return string(p)
	}
}

func (a *App) resolveProductMCPBin() (string, error) {
	a.aiDiag.mu.Lock()
	custom := a.aiDiag.mcpBin
	a.aiDiag.mu.Unlock()
	if custom != "" {
		return custom, nil
	}
	return findProductMCPBin()
}

func findProductMCPBin() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", errors.New("nao foi possivel localizar o binario infranet-ai-mcp ao lado do aplicativo")
	}
	cand := filepath.Join(filepath.Dir(exe), "infranet-ai-mcp")
	// ignored: only file existence of the sibling binary is checked.
	if _, statErr := os.Stat(cand); statErr != nil {
		return "", errors.New("binário infranet-ai-mcp indisponível; confira a instalação")
	}
	return cand, nil
}
