package aidiag_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/golden"
)

type namedPayload struct {
	name string
	text string
}

func buildGoldenFixtureReader(t *testing.T, root string) (*aidiag.MemoryReader, []string, int) {
	t.Helper()
	cpu := 42
	reader := aidiag.NewMemoryReader(
		equipment.Device{ID: "dev-ap-norte", Name: "AP-NORTE", Address: "10.99.88.1", Role: equipment.RoleAP, Active: true},
		equipment.Device{ID: "dev-ccr-borda", Name: "CCR-BORDA-01", Address: "192.168.55.10", Role: equipment.RoleConcentrator, Active: true},
	)
	reader.Events = []domaidiag.StoredEvent{
		{
			Kind: "PPPOE_DROP", DeviceID: "dev-ap-norte", At: "2026-12-01T10:00:00Z",
			Login: "joao.silva", Reason: "queda de Maria Souza na Rua das Flores 123 em AP-NORTE comment=\"comentario-interno-cliente\"",
		},
		{
			Kind: "PPPOE_DROP", DeviceID: "dev-ccr-borda", At: "2026-12-01T10:05:00Z",
			Login: "maria.souza", Reason: "timeout 192.168.55.10 AA:BB:CC:DD:EE:FF secret=segredo-super-confidencial",
		},
	}
	reader.Sessions = []domaidiag.StoredPPPoESession{
		{DeviceID: "dev-ccr-borda", Login: "joao.silva", Address: "100.64.10.22", CallerID: "AA:BB:CC:11:22:33", State: "active"},
		{DeviceID: "dev-ccr-borda", Login: "maria.souza", Address: "100.64.10.23", CallerID: "AA:BB:CC:11:22:44", State: "active"},
	}
	reader.Health["dev-ap-norte"] = &domaidiag.StoredHealth{
		DeviceID: "dev-ap-norte", Model: "RB922", Version: "7.15", Uptime: "10d", CPU: &cpu, Counts: map[string]int{"clients": 14},
	}
	reader.ExtraTerms = []aidiag.KnownTerm{
		{Value: "Maria Souza", Kind: domaidiag.KindClient},
		{Value: "Rua das Flores 123", Kind: domaidiag.KindAddress},
		{Value: "Avenida Brasil 450", Kind: domaidiag.KindAddress},
	}
	var goldenFiles []string
	totalLines := 0
	for _, entry := range golden.Manifest {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.Path)))
		if err != nil {
			t.Fatalf("read golden %s: %v", entry.Path, err)
		}
		goldenFiles = append(goldenFiles, entry.Path)
		for _, line := range strings.Split(string(raw), "\n") {
			totalLines++
			if strings.TrimSpace(line) != "" {
				reader.Logs = append(reader.Logs, equipment.LogRow{
					At: "10:00:00", Category: "system", Severity: "info", Message: line,
				})
			}
		}
	}
	return reader, goldenFiles, totalLines
}

func collectAllSevenMCPToolsOutputs(
	t *testing.T, ctx context.Context, srv *aidiag.MCPServer, reader *aidiag.MemoryReader, goldenFiles []string,
) []namedPayload {
	t.Helper()
	root := repoRootDir(t)
	calls := []struct {
		tool domaidiag.ToolName
		args string
	}{
		{domaidiag.ToolSummary, `{}`},
		{domaidiag.ToolEvents, `{}`},
		{domaidiag.ToolLog, `{"equipamento":"equip-0001"}`},
		{domaidiag.ToolHealth, `{"equipamento":"equip-0001"}`},
		{domaidiag.ToolPPPoE, `{}`},
		{domaidiag.ToolPresence, `{}`},
	}
	out := make([]namedPayload, 0, len(calls)+len(goldenFiles))
	for _, tc := range calls {
		res := srv.CallTool(ctx, tc.tool, json.RawMessage(tc.args))
		if res.IsError {
			t.Fatalf("tool %s failed: %s", tc.tool, res.Text())
		}
		out = append(out, namedPayload{name: string(tc.tool), text: res.Text()})
	}
	for _, relPath := range goldenFiles {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
		if err != nil {
			t.Fatalf("read golden %s: %v", relPath, err)
		}
		reader.LiveOut["log"] = string(raw)
		res := srv.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"equip-0001","comando":"log"}`))
		if res.IsError {
			t.Fatalf("ler_agora failed on %s: %s", relPath, res.Text())
		}
		out = append(out, namedPayload{name: "ler_agora:" + relPath, text: res.Text()})
	}
	return out
}

func captureAskCLIStdin(
	t *testing.T, ctx context.Context, diagStore *storage.AIDiagStore,
	reader *aidiag.MemoryReader, session domaidiag.SessionContext,
) string {
	t.Helper()
	dir := t.TempDir()
	stdinFile := filepath.Join(dir, "captured-stdin.txt")
	fakeBin := filepath.Join(dir, "claude")
	script := "#!/bin/sh\ncat > \"" + stdinFile + "\"\n" +
		`printf '{"type":"result","subtype":"success","is_error":false,"result":"Equipamento equip-0001 ok."}'` + "\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0700); err != nil {
		t.Fatalf("write fake claude: %v", err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	conn := aidiag.NewCLIConnector(aidiag.NewPseudonymizer(diagStore), diagStore)
	conn.SetReader(reader)
	_, err := conn.Ask(ctx, aidiag.AskRequest{
		Provider:   domaidiag.ProviderClaude,
		ScopeLabel: "AP-NORTE",
		Question:   "Por que o cliente joao.silva caiu hoje no AP-NORTE (10.99.88.1)? E a Maria Souza na Rua das Flores 123?",
		Session:    session,
		Reader:     reader,
	})
	if err != nil {
		t.Fatalf("Ask with fake CLI failed: %v", err)
	}
	raw, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatalf("read captured stdin: %v", err)
	}
	return string(raw)
}

func scanPayloadsForPII(t *testing.T, payloads []namedPayload, forbidden []string) int {
	t.Helper()
	ipRe := regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`)
	macRe := regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	findings := 0
	for _, p := range payloads {
		if m := ipRe.FindString(p.text); m != "" {
			t.Errorf("payload %s leaked IP %q", p.name, m)
			findings++
		}
		if m := macRe.FindString(p.text); m != "" {
			t.Errorf("payload %s leaked MAC %q", p.name, m)
			findings++
		}
		lower := strings.ToLower(p.text)
		for _, term := range forbidden {
			if strings.Contains(lower, strings.ToLower(term)) {
				t.Errorf("payload %s leaked forbidden term %q", p.name, term)
				findings++
			}
		}
	}
	return findings
}

// Item 3: Limite de ler_agora persiste entre processos distintos (6/min equipamento, 20/min empresa).
func TestLiveReadRateLimitPersistsAcrossProcesses(t *testing.T) {
	ctx := context.Background()
	stateDir := newTestStateDir(t)
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	devs := []equipment.Device{
		{ID: "dev-1", Name: "AP-1", Address: "10.0.0.1"},
		{ID: "dev-2", Name: "AP-2", Address: "10.0.0.2"},
		{ID: "dev-3", Name: "AP-3", Address: "10.0.0.3"},
		{ID: "dev-4", Name: "AP-4", Address: "10.0.0.4"},
	}
	newProcServer := func(queryID string) *aidiag.MCPServer {
		return aidiag.NewMCPServer(aidiag.MCPServerConfig{
			Pseudonyms: diagStore,
			Audit:      diagStore,
			Limiter:    diagStore,
			Reader:     aidiag.NewMemoryReader(devs...),
			QueryID:    queryID,
			Limits:     domaidiag.DefaultRateLimitConfig(),
			Session: func(context.Context) domaidiag.SessionContext {
				return domaidiag.SessionContext{
					Authenticated: true, UserName: "carlos.tec", Role: access.RoleTechnician,
					CompanyID: "company-alpha", LocalPC: true,
				}
			},
		})
	}

	// Process 1 performs 4 live reads on equip-0001; Process 2 performs 2 more (6/6), 7th is RATE_LIMITED.
	proc1 := newProcServer("q-1")
	for i := 0; i < 4; i++ {
		if res := proc1.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"equip-0001","comando":"resource"}`)); res.IsError {
			t.Fatalf("proc1 read %d failed: %s", i+1, res.Text())
		}
	}
	proc2 := newProcServer("q-2")
	for i := 0; i < 2; i++ {
		if res := proc2.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"equip-0001","comando":"resource"}`)); res.IsError {
			t.Fatalf("proc2 read %d failed: %s", i+1, res.Text())
		}
	}
	blocked := proc2.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"equip-0001","comando":"resource"}`))
	if !blocked.IsError || !strings.Contains(blocked.Text(), string(domaidiag.CodeRateLimited)) {
		t.Fatalf("expected per-device RATE_LIMITED across processes, got %s", blocked.Text())
	}

	// Continue across other devices in Process 2 + Process 3 until hitting 20/min company limit.
	proc3 := newProcServer("q-3")
	for _, alias := range []string{"equip-0002", "equip-0003"} {
		for i := 0; i < 6; i++ {
			if res := proc3.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"`+alias+`","comando":"resource"}`)); res.IsError {
				t.Fatalf("proc3 %s read %d failed: %s", alias, i+1, res.Text())
			}
		}
	}
	// Total so far: 6 (dev-1) + 6 (dev-2) + 6 (dev-3) = 18. Next 2 on dev-4 reach 20; 3rd hits company limit.
	for i := 0; i < 2; i++ {
		if res := proc3.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"equip-0004","comando":"resource"}`)); res.IsError {
			t.Fatalf("proc3 dev-4 read %d failed: %s", i+1, res.Text())
		}
	}
	compBlocked := proc3.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"equip-0004","comando":"resource"}`))
	if !compBlocked.IsError || !strings.Contains(compBlocked.Text(), "limite por minuto da empresa") {
		t.Fatalf("expected per-company RATE_LIMITED at 21st read, got %s", compBlocked.Text())
	}
}

// Item 4: MCP recusa se a empresa aberta mudou e liga registros ao query_id da pergunta.
func TestMCPRejectsCompanyChangeAndLinksToolReadsToQueryID(t *testing.T) {
	ctx := context.Background()
	stateDir := newTestStateDir(t)
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	activeCompany := "company-alpha"
	srv := aidiag.NewMCPServer(aidiag.MCPServerConfig{
		Pseudonyms:        diagStore,
		Audit:             diagStore,
		Limiter:           diagStore,
		Reader:            aidiag.NewMemoryReader(equipment.Device{ID: "dev-1", Name: "AP-NORTE", Address: "10.0.0.1"}),
		QueryID:           "query-100",
		ExpectedCompanyID: "company-alpha",
		Session: func(context.Context) domaidiag.SessionContext {
			return domaidiag.SessionContext{
				Authenticated: true, UserName: "ana.admin", Role: access.RoleAdmin,
				CompanyID: activeCompany, LocalPC: true,
			}
		},
	})

	if res := srv.CallTool(ctx, domaidiag.ToolSummary, json.RawMessage(`{}`)); res.IsError {
		t.Fatalf("expected OK before company switch, got %s", res.Text())
	}
	// Record an unrelated query read so we verify ListQueryReads isolates by query_id.
	if err := diagStore.RecordQuery(ctx, domaidiag.AuditRecord{
		QueryID: "query-other", UserName: "ana.admin", UserRole: access.RoleAdmin,
		CompanyID: "company-alpha", Tools: []string{string(domaidiag.ToolEvents)},
		Status: domaidiag.CodeOK, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("record other query: %v", err)
	}

	reads, err := diagStore.ListQueryReads(ctx, "company-alpha", "query-100")
	if err != nil || len(reads) != 1 || reads[0].UserName != "ana.admin" || reads[0].UserRole != access.RoleAdmin {
		t.Fatalf("expected 1 read linked to query-100 by ana.admin/admin, got err=%v reads=%+v", err, reads)
	}

	// Switch active company -> MCP must refuse with FORBIDDEN.
	activeCompany = "company-beta"
	res := srv.CallTool(ctx, domaidiag.ToolSummary, json.RawMessage(`{}`))
	if !res.IsError || !strings.Contains(res.Text(), string(domaidiag.CodeForbidden)) {
		t.Fatalf("expected FORBIDDEN after company change, got %s", res.Text())
	}
}
