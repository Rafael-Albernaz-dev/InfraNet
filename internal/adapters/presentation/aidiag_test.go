package presentation

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

type stubAIIPC struct {
	name, profile, role string
	store               *storage.AIDiagStore
}

func (s stubAIIPC) Call(ctx context.Context, q ipcRequest) ipcResponse {
	if strings.HasPrefix(q.Op, "aidiag.") {
		return s.handleAIDiag(ctx, q)
	}
	return ipcResponse{
		Code: "OK",
		Data: &ipc.Data{
			Authenticated:   true,
			Name:            s.name,
			Profile:         s.profile,
			Activation:      "act-1",
			CollectorAccess: &ipc.CollectorAccessView{Role: s.role},
		},
	}
}

func (s stubAIIPC) handleAIDiag(ctx context.Context, q ipcRequest) ipcResponse {
	if s.store == nil || q.AIDiag == nil {
		return ipcResponse{Code: foundation.Unavailable}
	}
	in := q.AIDiag
	companyID := in.CompanyID
	if companyID == "" {
		companyID = s.profile
	}
	view := &ipc.AIDiagView{}
	switch q.Op {
	case "aidiag.pseudonymize":
		alias, err := s.store.LookupOrCreate(ctx, companyID, domaidiag.EntityKind(in.Kind), in.Value)
		if err != nil {
			return ipcResponse{Code: foundation.Unavailable}
		}
		view.Alias = alias
	case "aidiag.resolve":
		val, found, err := s.store.Resolve(ctx, companyID, in.Alias)
		if err != nil {
			return ipcResponse{Code: foundation.Unavailable}
		}
		view.Value, view.Found = val, found
	case "aidiag.record_query":
		if in.Record == nil || s.store.RecordQuery(ctx, *in.Record) != nil {
			return ipcResponse{Code: foundation.Unavailable}
		}
	case "aidiag.list_queries":
		recs, err := s.store.ListQueries(ctx, companyID, in.Limit)
		if err != nil {
			return ipcResponse{Code: foundation.Unavailable}
		}
		view.Records = recs
	case "aidiag.list_query_reads":
		recs, err := s.store.ListQueryReads(ctx, companyID, in.QueryID)
		if err != nil {
			return ipcResponse{Code: foundation.Unavailable}
		}
		view.Records = recs
	default:
		return ipcResponse{Code: foundation.Invalid}
	}
	return ipcResponse{Code: foundation.OK, Data: &ipc.Data{Authenticated: true, AIDiag: view}}
}

func (stubAIIPC) ResetIntentPending() (bool, error)           { return false, nil }
func (stubAIIPC) BeginResetIntent() (*ipc.ResetIntent, error) { return nil, nil }
func (stubAIIPC) LockResetIntent() (*ipc.ResetIntent, error)  { return nil, nil }

func newTestAIDiagStore(t *testing.T) (*storage.Store, *storage.AIDiagStore) {
	t.Helper()
	root, err := os.MkdirTemp("", "aidiag-pres-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// ignored: temporary test directory cleanup is best-effort.
		_ = os.RemoveAll(root)
	})
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	st, err := storage.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// ignored: test store close is best-effort.
		_ = st.Close()
	})
	v := vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{0x33}, 32), nil })
	return st, st.AIDiagStore(v)
}

func waitForPID(t *testing.T, pidFile string) int {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if parsed, convErr := strconv.Atoi(strings.TrimSpace(string(raw))); convErr == nil && parsed > 0 {
				return parsed
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("fake CLI process did not start")
	return 0
}

func waitForExit(t *testing.T, pid int) {
	t.Helper()
	started := time.Now()
	deadline := started.Add(time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			t.Logf("provider process exited in %s", time.Since(started))
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("CLI child pid %d is still alive after cancel", pid)
}

func waitForCancelledHistory(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		hist := app.AIHistory("company-alpha", "act-1")
		if hist.Code == "OK" && len(hist.Items) > 0 && hist.Items[0].Status == string(domaidiag.CodeCancelled) {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("expected CANCELLED record in AIHistory, got %+v", app.AIHistory("company-alpha", "act-1"))
}

func TestAIAskCancelTerminatesProcessAndRecordsCancelledAudit(t *testing.T) {
	_, diagStore := newTestAIDiagStore(t)
	root := t.TempDir()
	pidFile := filepath.Join(root, "child.pid")
	fakeBin := t.TempDir()
	script := "#!/bin/sh\necho $$ > \"" + pidFile + "\"\nsleep 30\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "claude"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	fakeMCP := filepath.Join(fakeBin, "infranet-ai-mcp")
	if err := os.WriteFile(fakeMCP, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))

	app := newApp(stubAIIPC{name: "tec1", profile: "company-alpha", role: string(access.RoleTechnician), store: diagStore})
	app.aiDiag.stateDir = root
	app.aiDiag.mcpBin = fakeMCP
	app.aiDiag.reader = aidiag.NewMemoryReader()
	if err := aidiag.SaveBindingSettings(root, aidiag.BindingSettings{
		Default: domaidiag.ProviderClaude, TimeoutSec: 120,
		Providers: map[domaidiag.Provider]aidiag.ProviderBinding{
			domaidiag.ProviderClaude: {Provider: domaidiag.ProviderClaude, Model: "sonnet", Effort: "medium"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	started := app.AIAskStart(AIQuestionInput{
		Profile: "company-alpha", Activation: "act-1", Provider: "claude", Scope: "AP-NORTE", Question: "o que houve?",
	})
	if started.Code != "OK" || started.Job == nil {
		t.Fatalf("AIAskStart failed: %+v", started)
	}
	pid := waitForPID(t, pidFile)
	cancelled := app.AIAskCancel(started.Job.ID)
	if cancelled.Code != "OK" || cancelled.Job == nil || cancelled.Job.State != "CANCELLED" {
		t.Fatalf("AIAskCancel failed: %+v", cancelled)
	}
	waitForExit(t, pid)
	waitForCancelledHistory(t, app)
}

func TestAIAskProgressShowsEveryFailedCall(t *testing.T) {
	app := newApp(nil)
	const jobID = "query-fixture"
	app.putAIJob(jobID, &aiRunningJob{job: AIAskJob{ID: jobID, State: "RUNNING"}, started: time.Now()})
	app.updateAIProgress(jobID, aidiag.Progress{
		Phase: aidiag.PhaseTool, Tool: "eventos", Target: "AP-FIXTURE", Window: "3600 s",
	})
	want := []string{"erro UNAVAILABLE", "erro INVALID_REQUEST", "erro RATE_LIMITED"}
	for _, target := range want {
		app.updateAIProgress(jobID, aidiag.Progress{Phase: aidiag.PhaseTool, Tool: "eventos", Target: target, Done: true})
	}
	steps := app.AIAskStatus(jobID).Job.Steps
	if len(steps) != len(want) {
		t.Fatalf("esperava um passo por chamada, recebi %+v", steps)
	}
	for i, step := range steps {
		if !step.Done || step.Target != want[i] || step.Tool != "eventos" || step.Window != "" {
			t.Fatalf("passo %d: %+v", i, step)
		}
	}
}

func seedHistoryTestQueries(t *testing.T, diagStore *storage.AIDiagStore) {
	t.Helper()
	for _, user := range []string{"admin-01", "tecnico-02"} {
		if err := diagStore.RecordQuery(context.Background(), domaidiag.AuditRecord{
			ID: "q-" + user, QueryID: "q-" + user,
			UserName: user, UserRole: access.RoleTechnician, CompanyID: "company-alpha",
			Provider: domaidiag.ProviderClaude, Model: "sonnet", Effort: "medium", Tools: []string{"ask"},
			ScopeLabel: "AP-NORTE", Question: "pergunta de " + user,
			Answer: "resposta real para " + user, Steps: []string{"eventos AP-NORTE · 0,4 s"},
			DurationMS: 5000, Status: domaidiag.CodeOK, CreatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := diagStore.RecordQuery(context.Background(), domaidiag.AuditRecord{
		ID: "q-old", QueryID: "q-old",
		UserName: "admin-01", UserRole: access.RoleAdmin, CompanyID: "company-alpha",
		Provider: domaidiag.ProviderCodex, Tools: []string{"ask"},
		ScopeLabel: "cliente-0007", QuestionMasked: "pergunta antiga cliente-0007",
		DurationMS: 4000, Status: domaidiag.CodeOK, CreatedAt: time.Now().UTC().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	for _, read := range []domaidiag.AuditRecord{
		{
			QueryID: "q-tecnico-02", UserName: "tecnico-02", UserRole: access.RoleTechnician,
			CompanyID: "company-alpha", Tools: []string{string(domaidiag.ToolEvents)},
			Status: domaidiag.CodeOK, CreatedAt: time.Now().UTC(),
		},
		{
			QueryID: "q-admin-01", UserName: "admin-01", UserRole: access.RoleAdmin,
			CompanyID: "company-alpha", Tools: []string{string(domaidiag.ToolLog)},
			Status: domaidiag.CodeOK, CreatedAt: time.Now().UTC(),
		},
	} {
		if err := diagStore.RecordQuery(context.Background(), read); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAIHistoryScopesTechnicianToOwnQueriesAndAdminToAll(t *testing.T) {
	_, diagStore := newTestAIDiagStore(t)
	seedHistoryTestQueries(t, diagStore)

	techApp := newApp(stubAIIPC{name: "tecnico-02", profile: "company-alpha", role: string(access.RoleTechnician), store: diagStore})
	techHist := techApp.AIHistory("company-alpha", "act-1")
	if techHist.Code != "OK" || len(techHist.Items) != 1 || techHist.Items[0].Who != "tecnico-02" {
		t.Fatalf("technician should see only own history, got %+v", techHist)
	}
	item := techHist.Items[0]
	if item.WhatRead != "eventos" || item.Answer != "resposta real para tecnico-02" ||
		item.Model != "sonnet" || item.Effort != "medium" || len(item.Steps) != 1 {
		t.Fatalf("history item missing full conversation fields: %+v", item)
	}

	adminApp := newApp(stubAIIPC{name: "admin-01", profile: "company-alpha", role: string(access.RoleAdmin), store: diagStore})
	adminHist := adminApp.AIHistory("company-alpha", "act-1")
	if adminHist.Code != "OK" || len(adminHist.Items) != 3 {
		t.Fatalf("admin should see all company history (3), got %+v", adminHist)
	}
	oldRow := adminHist.Items[2]
	if oldRow.Question != "pergunta antiga cliente-0007" || oldRow.Answer != "" {
		t.Fatalf("old row must keep question_masked and empty answer, got %+v", oldRow)
	}
}

// Item 7: findProductMCPBin must never fall back to PATH or bare binary name.
func TestFindProductMCPBinRejectsPathFallback(t *testing.T) {
	fakeBin := t.TempDir()
	if err := os.WriteFile(filepath.Join(fakeBin, "infranet-ai-mcp"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))
	if got, err := findProductMCPBin(); err == nil {
		t.Fatalf("expected error when sibling infranet-ai-mcp is missing (even if present in PATH), got %q", got)
	}
}
