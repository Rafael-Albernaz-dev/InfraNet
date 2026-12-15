package presentation

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	adapter "infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
)

const passwordAICollector = "isolated collector history fixture"

func aiCollectorFixture(t *testing.T) (*operationalRig, func() *App, string) {
	t.Helper()
	local, remote := newOperationalRig(t), newOperationalRig(t)
	desktop, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ipc.AttachAIDiag(local.server, local.st.AIDiagStore(local.provider), desktop)
	const password = passwordAICollector
	if remote.app.Register("fixture", password).Code != "OK" || remote.app.AckRecovery().Code != "OK" ||
		remote.app.Login("fixture", password, false).Code != "OK" {
		t.Fatal("collector account")
	}
	company := remote.app.CreateCompany("Synthetic")
	if company.Code != "OK" {
		t.Fatal(company.Code)
	}
	profile := company.Companies[0].ID
	dir := filepath.Join(local.root, "client")
	const id = "0102030405060708"
	client, site, _ := fixtureCollectorClient(t, remote, dir, id)
	site.User = "fixture"
	if err := saveCollectorConfiguration(dir, collectorConfiguration{
		OnServer: true, Host: site.Host, ActiveCollector: id, SelectedCompany: profile,
		Servers:   map[string]ipc.DesktopCollector{id: site},
		Companies: map[string]ipc.DesktopCollectorCompany{profile: {Name: "Synthetic", Collector: id, Role: string(access.RoleAdmin)}},
	}); err != nil {
		t.Fatal(err)
	}
	client.CloseCollectorRelay()
	open := func() *App {
		uid := uint32(os.Getuid())
		app := NewCollectorDesktop(ipc.NewAccountClient(filepath.Join(local.root, "runtime"), dir, uid), dir, uid)
		t.Cleanup(app.collector.remote.CloseCollectorRelay)
		return app
	}
	return local, open, profile
}

func TestAICollectorHistoryWithoutLocalLogin(t *testing.T) {
	local, open, profile := aiCollectorFixture(t)
	const password = passwordAICollector
	app := open()
	st := app.Login("fixture", password, true)
	if !st.Authenticated || st.Profile != profile {
		t.Fatalf("collector login: %s", st.Code)
	}
	store := app.aiDiagStore(profile, st.Activation)
	before := time.Now()
	rec := aidiag.AuditRecord{ID: "question", QueryID: "question", CompanyID: profile, UserName: st.Name, UserRole: access.RoleAdmin,
		Provider: aidiag.ProviderClaude, Tools: []string{"ask"}, ScopeLabel: "AP-A",
		Question: "Sinal?", Answer: "**Estável**", Status: aidiag.CodeOK}
	askCollectorFixture(t, app, st, rec)
	checkCollectorHistory(t, app, profile, rec)
	if elapsed := time.Since(before); elapsed > 10*time.Second {
		t.Fatal(elapsed)
	} else {
		t.Log("record and list:", elapsed)
	}
	if _, err := app.aiDiagStore(profile, "wrong-activation").ListQueries(t.Context(), profile, 10); err == nil {
		t.Fatal("stale activation accepted")
	}
	if _, err := store.ListCompanyAliases(t.Context(), profile); err == nil {
		t.Fatal("collector granted local vault access")
	}
	app.collector.remote.CloseCollectorRelay()
	checkCollectorHistory(t, open(), profile, rec)
	localRows, err := local.st.AIDiagStore(local.provider).ListQueries(t.Context(), profile, 10)
	if err != nil || len(localRows) != 1 {
		t.Fatal("missing local record", err)
	}
	rec.CompanyID = "00000000-0000-0000-0000-000000000001"
	rec.ID = "outside"
	if err := store.RecordQuery(t.Context(), rec); err == nil {
		t.Fatal("other company accepted")
	}
}

func checkCollectorHistory(t *testing.T, app *App, profile string, rec aidiag.AuditRecord) {
	t.Helper()
	st := app.Status()
	got := app.AIHistory(profile, st.Activation)
	if got.Code != "OK" || len(got.Items) != 1 || got.Items[0].Answer != rec.Answer || got.Items[0].Question != rec.Question {
		t.Fatalf("collector history: %s, %d rows", got.Code, len(got.Items))
	}
}

func askCollectorFixture(t *testing.T, app *App, st Result, rec aidiag.AuditRecord) {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
cat >/dev/null
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"**Estável**"}'
`
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	app.aiDiag.stateDir = dir
	app.aiDiag.reader = adapter.NewMemoryReader()
	app.aiDiag.mcpBin = filepath.Join(dir, "infranet-ai-mcp")
	if err := os.WriteFile(app.aiDiag.mcpBin, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := adapter.SaveBindingSettings(dir, adapter.BindingSettings{
		Default: rec.Provider, TimeoutSec: 120,
		Providers: map[aidiag.Provider]adapter.ProviderBinding{rec.Provider: {Provider: rec.Provider, Model: "sonnet", Effort: "medium"}},
	}); err != nil {
		t.Fatal(err)
	}
	started := app.AIAskStart(AIQuestionInput{
		Profile: st.Profile, Activation: st.Activation, Provider: string(rec.Provider), Scope: rec.ScopeLabel, Question: rec.Question,
	})
	if started.Code != "OK" || started.Job == nil {
		t.Fatal(started.Code)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		got := app.AIAskStatus(started.Job.ID)
		if got.Code != "OK" || got.Job == nil {
			t.Fatal(got.Code)
		}
		if got.Job.State == "RUNNING" {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if got.Job.State != "SUCCEEDED" || got.Job.HistoryError != "" || got.Job.Answer != rec.Answer {
			t.Fatal(got.Job.State, got.Job.HistoryError, got.Job.Error)
		}
		return
	}
	t.Fatal("question not complete in 10s")
}
