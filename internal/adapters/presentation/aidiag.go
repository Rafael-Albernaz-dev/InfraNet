package presentation

import (
	"context"
	"errors"
	"fmt"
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
	Code string                  `json:"code"`
	CLIs []aidiag.ProviderStatus `json:"clis"`
}

type AICitedEvent struct {
	Label    string `json:"label"`
	DeviceID string `json:"device_id,omitempty"`
}

type AIAskJob struct {
	ID          string         `json:"id"`
	State       string         `json:"state"`
	Provider    string         `json:"provider"`
	ProviderLbl string         `json:"provider_label"`
	Scope       string         `json:"scope"`
	Question    string         `json:"question"`
	Answer      string         `json:"answer,omitempty"`
	CitedEvents []AICitedEvent `json:"cited_events,omitempty"`
	WhatRead    string         `json:"what_read,omitempty"`
	ElapsedSec  int            `json:"elapsed_sec"`
	CompletedAt string         `json:"completed_at,omitempty"`
	Error       string         `json:"error,omitempty"`
}

type AIAskResult struct {
	Code string    `json:"code"`
	Job  *AIAskJob `json:"job,omitempty"`
}

type AIHistoryItem struct {
	ID         string `json:"id"`
	When       string `json:"when"`
	Who        string `json:"who"`
	AI         string `json:"ai"`
	Scope      string `json:"scope"`
	Question   string `json:"question"`
	WhatRead   string `json:"what_read"`
	Duration   string `json:"duration"`
	Status     string `json:"status"`
	OccurredAt string `json:"occurred_at"`
}

type AIHistoryResult struct {
	Code  string          `json:"code"`
	Items []AIHistoryItem `json:"items"`
}

type aiRunningJob struct {
	job    AIAskJob
	cancel context.CancelFunc
}

type aiDiagJobs struct {
	mu       sync.Mutex
	jobs     map[string]*aiRunningJob
	stateDir string
	mcpBin   string
	reader   domaidiag.NetworkReader
}

type aiExecContext struct {
	session    domaidiag.SessionContext
	activation string
	initial    AIAskJob
	model      string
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
			client := a.localAIClient()
			if client == nil {
				return nil, foundation.Unavailable
			}
			r := client.Call(ctx, ipc.Request{
				Op:                 op,
				ExpectedProfile:    profile,
				ExpectedActivation: activation,
				AIDiag:             in,
			})
			if r.Code != foundation.OK || r.Data == nil || r.Data.AIDiag == nil {
				if r.Code == foundation.OK {
					return nil, foundation.Unavailable
				}
				return nil, r.Code
			}
			return r.Data.AIDiag, foundation.OK
		},
	)
}

func (a *App) localAIClient() ipcClient {
	if a.collector != nil && a.collector.local != nil {
		return a.collector.local
	}
	return a.client
}

func (a *App) aiNetworkReader() domaidiag.NetworkReader {
	a.aiDiag.mu.Lock()
	custom := a.aiDiag.reader
	a.aiDiag.mu.Unlock()
	if custom != nil {
		return custom
	}
	runtimeDir := os.Getenv("INFRADESKTOP_RUNTIME")
	sessionDir := os.Getenv("XDG_RUNTIME_DIR")
	stateDir := a.aiStateRoot()
	uid := uint32(os.Getuid())
	return aidiag.NewIPCReader(func() *ipc.InspectClient {
		return ipc.NewDesktopInspectClient(runtimeDir, sessionDir, stateDir, uid)
	})
}

func (a *App) AIStatus() AIStatusResult {
	return AIStatusResult{
		Code: "OK",
		CLIs: aidiag.DetectLocalCLIs(nil, nil),
	}
}

func (a *App) AIAskStart(profile, activation, provider, model, scope, question string) AIAskResult {
	st := a.Status()
	if st.Code != "OK" || !st.Authenticated || profile == "" || st.Profile != profile {
		return AIAskResult{Code: "UNAUTHENTICATED"}
	}
	prov, ok := domaidiag.NormalizeProvider(provider)
	if !ok || strings.TrimSpace(question) == "" {
		return AIAskResult{Code: "INVALID_REQUEST"}
	}
	if activation == "" {
		activation = st.Activation
	}
	jobID := uuid.NewString()
	scopeLbl := strings.TrimSpace(scope)
	if scopeLbl == "" {
		scopeLbl = "Toda a empresa"
	}
	runCtx, cancel := context.WithTimeout(context.Background(), aidiag.DefaultAskTimeout)
	initial := AIAskJob{
		ID: jobID, State: "RUNNING", Provider: string(prov),
		ProviderLbl: providerDisplayName(prov), Scope: scopeLbl, Question: strings.TrimSpace(question),
	}
	a.putAIJob(jobID, &aiRunningJob{job: initial, cancel: cancel})
	execCtx := aiExecContext{
		model: model, initial: initial, activation: activation,
		session: sessionFromStatus(st, profile),
	}
	go a.runAIJob(runCtx, cancel, execCtx)
	return AIAskResult{Code: "OK", Job: &initial}
}

func (a *App) runAIJob(ctx context.Context, cancel context.CancelFunc, ec aiExecContext) {
	defer cancel()
	started := time.Now()
	mcpBin, err := a.resolveProductMCPBin()
	if err != nil {
		a.finishAIJob(ec.initial.ID, nil, err, 1, "somente leitura via MCP")
		return
	}
	diagStore := a.aiDiagStore(ec.session.CompanyID, ec.activation)
	reader := a.aiNetworkReader()
	connector := aidiag.NewCLIConnector(aidiag.NewPseudonymizer(diagStore), diagStore)
	connector.SetReader(reader)
	mcpArgs := []string{
		"--client-state", a.aiStateRoot(),
		"--provider", ec.initial.Provider,
		"--query-id", ec.initial.ID,
		"--user-name", ec.session.UserName,
		"--user-role", string(ec.session.Role),
		"--company-id", ec.session.CompanyID,
	}
	if ec.model != "" {
		mcpArgs = append(mcpArgs, "--model", ec.model)
	}
	resp, err := connector.Ask(ctx, aidiag.AskRequest{
		QueryID:    ec.initial.ID,
		Provider:   domaidiag.Provider(ec.initial.Provider),
		Model:      ec.model,
		ScopeLabel: ec.initial.Scope,
		Question:   ec.initial.Question,
		Session:    ec.session,
		Reader:     reader,
		MCPBinary:  mcpBin,
		MCPArgs:    mcpArgs,
	})
	elapsed := max(1, int(time.Since(started).Seconds()))
	whatRead := summarizeQueryReads(context.Background(), diagStore, ec.session.CompanyID, ec.initial.ID)
	a.finishAIJob(ec.initial.ID, resp, err, elapsed, whatRead)
}

func (a *App) finishAIJob(jobID string, resp *aidiag.AskResponse, err error, elapsed int, whatRead string) {
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	entry := a.aiDiag.jobs[jobID]
	if entry == nil {
		return
	}
	entry.job.ElapsedSec = elapsed
	entry.job.CompletedAt = time.Now().Format("15:04")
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
	cp := entry.job
	return AIAskResult{Code: "OK", Job: &cp}
}

func (a *App) AIAskCancel(jobID string) AIAskResult {
	a.aiDiag.mu.Lock()
	entry := a.aiDiag.jobs[jobID]
	if entry == nil {
		a.aiDiag.mu.Unlock()
		return AIAskResult{Code: "INVALID_REQUEST"}
	}
	entry.job.State = "CANCELLED"
	entry.job.Error = "Consulta cancelada pelo usuário."
	cancel := entry.cancel
	cp := entry.job
	a.aiDiag.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return AIAskResult{Code: "OK", Job: &cp}
}

func (a *App) AIHistory(profile, activation string) AIHistoryResult {
	st := a.Status()
	if st.Code != "OK" || !st.Authenticated || profile == "" || st.Profile != profile {
		return AIHistoryResult{Code: "UNAUTHENTICATED", Items: []AIHistoryItem{}}
	}
	if activation == "" {
		activation = st.Activation
	}
	diagStore := a.aiDiagStore(profile, activation)
	records, err := diagStore.ListQueries(context.Background(), profile, 100)
	if err != nil {
		return AIHistoryResult{Code: "UNAVAILABLE", Items: []AIHistoryItem{}}
	}
	session := sessionFromStatus(st, profile)
	pseudo := aidiag.NewPseudonymizer(diagStore)
	return AIHistoryResult{Code: "OK", Items: buildHistoryItems(records, session, pseudo, diagStore)}
}

func buildHistoryItems(
	records []domaidiag.AuditRecord, session domaidiag.SessionContext,
	pseudo *aidiag.Pseudonymizer, audit domaidiag.AuditStore,
) []AIHistoryItem {
	items := make([]AIHistoryItem, 0, len(records))
	for _, rec := range records {
		if len(rec.Tools) == 1 && rec.Tools[0] == "ask" {
			if session.Role == access.RoleTechnician && rec.UserName != session.UserName {
				continue
			}
			items = append(items, formatHistoryRow(rec, session, pseudo, audit))
		}
	}
	return items
}

func formatHistoryRow(
	rec domaidiag.AuditRecord, session domaidiag.SessionContext,
	pseudo *aidiag.Pseudonymizer, audit domaidiag.AuditStore,
) AIHistoryItem {
	scope := rec.ScopeLabel
	if scope == "" {
		scope = "Toda a empresa"
	}
	question := rec.QuestionMasked
	if pseudo != nil {
		if unmasked, code := pseudo.Unmask(context.Background(), session, scope); code == domaidiag.CodeOK {
			scope = unmasked
		}
		if unmasked, code := pseudo.Unmask(context.Background(), session, question); code == domaidiag.CodeOK {
			question = unmasked
		}
	}
	dur := fmt.Sprintf("%d s", max(1, rec.DurationMS/1000))
	if rec.Status == domaidiag.CodeCancelled {
		dur = "cancelada"
	}
	queryID := rec.QueryID
	if queryID == "" {
		queryID = rec.ID
	}
	whatRead := summarizeQueryReads(context.Background(), audit, rec.CompanyID, queryID)
	return AIHistoryItem{
		ID:         rec.ID,
		When:       rec.CreatedAt.Local().Format("02/01 15:04"),
		Who:        rec.UserName,
		AI:         providerDisplayName(rec.Provider),
		Scope:      scope,
		Question:   question,
		WhatRead:   whatRead,
		Duration:   dur,
		Status:     string(rec.Status),
		OccurredAt: rec.CreatedAt.UTC().Format(time.RFC3339),
	}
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

func summarizeQueryReads(
	ctx context.Context, store domaidiag.AuditStore, companyID, queryID string,
) string {
	if store == nil || strings.TrimSpace(queryID) == "" {
		return "somente leitura via MCP"
	}
	records, err := store.ListQueryReads(ctx, companyID, queryID)
	if err != nil {
		return "somente leitura via MCP"
	}
	var parts []string
	liveCount := 0
	for _, rec := range records {
		for _, t := range rec.Tools {
			if t == "ask" {
				continue
			}
			if t == string(domaidiag.ToolReadNow) {
				liveCount++
				continue
			}
			parts = append(parts, t)
		}
	}
	if liveCount > 0 {
		parts = append(parts, fmt.Sprintf("leitura agora %d×", liveCount))
	}
	if len(parts) == 0 {
		return "somente leitura via MCP"
	}
	return strings.Join(parts, " · ")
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
		return "", fmt.Errorf("binario infranet-ai-mcp nao encontrado em %s; reinstale o pacote InfraDesktop", cand)
	}
	return cand, nil
}
