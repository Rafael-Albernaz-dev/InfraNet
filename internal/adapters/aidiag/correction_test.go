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
			Login:  "joao.silva",
			Reason: "queda de joao.silva em AP-NORTE password=senha-evento-123 recovery_code=REC-9988-ZZ",
		},
		{
			Kind: "PPPOE_DROP", DeviceID: "dev-ccr-borda", At: "2026-12-01T10:05:00Z",
			Login:  "maria.souza",
			Reason: "timeout 192.168.55.10 AA:BB:CC:DD:EE:FF secret=segredo-super-confidencial",
		},
	}
	reader.Sessions = []domaidiag.StoredPPPoESession{
		{DeviceID: "dev-ccr-borda", Login: "joao.silva", Address: "100.64.10.22", CallerID: "AA:BB:CC:11:22:33", State: "active"},
		{DeviceID: "dev-ccr-borda", Login: "maria.souza", Address: "100.64.10.23", CallerID: "AA:BB:CC:11:22:44", State: "active"},
	}
	reader.Health["dev-ap-norte"] = &domaidiag.StoredHealth{
		DeviceID: "dev-ap-norte", Model: "RB922", Version: "7.15", Uptime: "10d", CPU: &cpu,
		Counts: map[string]int{"clients": 14, "secret": 99},
	}
	reader.Logs = appendGoldenLogs(t, root, &totalLinesHolder{})
	return reader, manifestPaths(), countManifestLines(t, root)
}

type totalLinesHolder struct{}

func manifestPaths() []string {
	paths := make([]string, 0, len(golden.Manifest))
	for _, entry := range golden.Manifest {
		paths = append(paths, entry.Path)
	}
	return paths
}

func countManifestLines(t *testing.T, root string) int {
	t.Helper()
	total := 0
	for _, entry := range golden.Manifest {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.Path)))
		if err != nil {
			t.Fatalf("read golden %s: %v", entry.Path, err)
		}
		total += len(strings.Split(string(raw), "\n"))
	}
	return total
}

func appendGoldenLogs(t *testing.T, root string, _ *totalLinesHolder) []equipment.LogRow {
	t.Helper()
	var rows []equipment.LogRow
	for _, entry := range golden.Manifest {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.Path)))
		if err != nil {
			t.Fatalf("read golden %s: %v", entry.Path, err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.TrimSpace(line) != "" {
				rows = append(rows, equipment.LogRow{At: "10:00:00", Category: "system", Severity: "info", Message: line})
			}
		}
	}
	rows = append(rows,
		equipment.LogRow{
			At: "10:01:00", Category: "system", Severity: "warning",
			Message: "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjE=\n-----END OPENSSH PRIVATE KEY-----",
		},
		equipment.LogRow{
			At: "10:01:01", Category: "system", Severity: "warning",
			Message: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialShouldNeverLeak admin@router",
		},
		equipment.LogRow{
			At: "10:01:02", Category: "system", Severity: "warning",
			Message: "invite_code=INV-SECRET-1234 token=tok-secret-9999 wrapped_key=wrap-secret-000",
		},
	)
	return rows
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
		{domaidiag.ToolLog, `{"equipamento":"AP-NORTE"}`},
		{domaidiag.ToolHealth, `{"equipamento":"AP-NORTE"}`},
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
		reader.LiveOut["log"] = string(raw) + "\nBearer secret-bearer-canary\nchap-secret=ppp-chap-canary\n"
		res := srv.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"AP-NORTE","comando":"log"}`))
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
		`printf '{"type":"result","subtype":"success","is_error":false,"result":"Equipamento AP-NORTE ok."}'` + "\n"
	if err := os.WriteFile(fakeBin, []byte(script), 0700); err != nil {
		t.Fatalf("write fake claude: %v", err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))

	conn := aidiag.NewCLIConnector(nil, diagStore)
	conn.SetReader(reader)
	_, err := conn.Ask(ctx, aidiag.AskRequest{
		Provider:   domaidiag.ProviderClaude,
		ScopeLabel: "AP-NORTE",
		Question:   "Por que joao.silva caiu no AP-NORTE (10.99.88.1)? password=cli-stdin-secret",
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

func scanPayloadsForSecrets(t *testing.T, payloads []namedPayload, forbidden []string) int {
	t.Helper()
	keyRe := regexp.MustCompile(`(?i)-----BEGIN|ssh-(?:ed25519|rsa|dss)\s+AAAA`)
	findings := 0
	for _, p := range payloads {
		if m := keyRe.FindString(p.text); m != "" {
			t.Errorf("payload %s leaked key pattern %q", p.name, m)
			findings++
		}
		lower := strings.ToLower(p.text)
		for _, secret := range forbidden {
			if strings.Contains(lower, strings.ToLower(secret)) {
				t.Errorf("payload %s leaked secret %q", p.name, secret)
				findings++
			}
		}
	}
	return findings
}

func TestLiveReadRateLimitPersistsAcrossProcesses(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(newTestStateDir(t))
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
			Audit: diagStore, Limiter: diagStore, Reader: aidiag.NewMemoryReader(devs...),
			QueryID: queryID, Limits: domaidiag.DefaultRateLimitConfig(), MaxToolCalls: 100,
			Session: func(context.Context) domaidiag.SessionContext {
				return domaidiag.SessionContext{
					Authenticated: true, UserName: "carlos.tec", Role: access.RoleTechnician,
					CompanyID: "company-alpha", LocalPC: true,
				}
			},
		})
	}

	proc1, proc2 := newProcServer("q-1"), newProcServer("q-2")
	for i := 0; i < 4; i++ {
		if res := proc1.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"AP-1","comando":"resource"}`)); res.IsError {
			t.Fatalf("proc1 read %d failed: %s", i+1, res.Text())
		}
	}
	for i := 0; i < 2; i++ {
		if res := proc2.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"AP-1","comando":"resource"}`)); res.IsError {
			t.Fatalf("proc2 read %d failed: %s", i+1, res.Text())
		}
	}
	blocked := proc2.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"AP-1","comando":"resource"}`))
	if !blocked.IsError || !strings.Contains(blocked.Text(), string(domaidiag.CodeRateLimited)) {
		t.Fatalf("expected per-device RATE_LIMITED across processes, got %s", blocked.Text())
	}

	proc3 := newProcServer("q-3")
	for _, devName := range []string{"AP-2", "AP-3"} {
		for i := 0; i < 6; i++ {
			payload := json.RawMessage(`{"equipamento":"` + devName + `","comando":"resource"}`)
			if res := proc3.CallTool(ctx, domaidiag.ToolReadNow, payload); res.IsError {
				t.Fatalf("proc3 %s read %d failed: %s", devName, i+1, res.Text())
			}
		}
	}
	for i := 0; i < 2; i++ {
		if res := proc3.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"AP-4","comando":"resource"}`)); res.IsError {
			t.Fatalf("proc3 AP-4 read %d failed: %s", i+1, res.Text())
		}
	}
	compBlocked := proc3.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"AP-4","comando":"resource"}`))
	if !compBlocked.IsError || !strings.Contains(compBlocked.Text(), "limite por minuto da empresa") {
		t.Fatalf("expected per-company RATE_LIMITED at 21st read, got %s", compBlocked.Text())
	}
}

func TestMCPRejectsCompanyChangeAndLinksToolReadsToQueryID(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	activeCompany := "company-alpha"
	srv := aidiag.NewMCPServer(aidiag.MCPServerConfig{
		Audit: diagStore, Limiter: diagStore,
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

	activeCompany = "company-beta"
	res := srv.CallTool(ctx, domaidiag.ToolSummary, json.RawMessage(`{}`))
	if !res.IsError || !strings.Contains(res.Text(), string(domaidiag.CodeForbidden)) {
		t.Fatalf("expected FORBIDDEN after company change, got %s", res.Text())
	}
}
