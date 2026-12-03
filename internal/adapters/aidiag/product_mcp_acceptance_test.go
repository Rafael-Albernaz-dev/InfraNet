package aidiag_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
)

func testVaultKey() []byte {
	return bytes.Repeat([]byte{0x42}, 32)
}

func newTestVault() *vault.Vault {
	return vault.New(func() ([]byte, error) { return testVaultKey(), nil })
}

func newTestStateDir(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "aidiag-")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	t.Cleanup(func() {
		// ignored: temporary test directory cleanup is best-effort.
		_ = os.RemoveAll(root)
	})
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatalf("chmod root: %v", err)
	}
	dir := filepath.Join(root, "state")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	return dir
}

func repoRootDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

// Aceite 1: Mesmo login na mesma empresa -> mesmo pseudonimo depois de reiniciar o daemon;
// outra empresa -> pseudonimo diferente.
func TestPseudonymStableAcrossRestartAndIsolatedByCompany(t *testing.T) {
	ctx := context.Background()
	stateDir := newTestStateDir(t)
	v := newTestVault()

	store1, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store 1: %v", err)
	}
	p1 := aidiag.NewPseudonymizer(store1.AIDiagStore(v))
	aliasA1, err := p1.Pseudonymize(ctx, "company-alpha", domaidiag.KindClient, "joao.silva")
	if err != nil {
		t.Fatalf("pseudonymize A1: %v", err)
	}
	if !strings.HasPrefix(aliasA1, "cliente-") {
		t.Fatalf("expected cliente- prefix, got %q", aliasA1)
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("close store 1: %v", err)
	}

	// Simulate daemon restart on the same persisted state directory.
	store2, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store 2: %v", err)
	}
	defer store2.Close()
	p2 := aidiag.NewPseudonymizer(store2.AIDiagStore(v))
	aliasA2, err := p2.Pseudonymize(ctx, "company-alpha", domaidiag.KindClient, "joao.silva")
	if err != nil {
		t.Fatalf("pseudonymize A2: %v", err)
	}
	if aliasA2 != aliasA1 {
		t.Fatalf("expected stable pseudonym after restart: got %q, want %q", aliasA2, aliasA1)
	}

	otherB, err := p2.Pseudonymize(ctx, "company-beta", domaidiag.KindClient, "outro.cliente")
	if err != nil {
		t.Fatalf("pseudonymize other B: %v", err)
	}
	if otherB != "cliente-0001" {
		t.Fatalf("expected per-company sequence starting at cliente-0001 for company-beta, got %q", otherB)
	}
	aliasB, err := p2.Pseudonymize(ctx, "company-beta", domaidiag.KindClient, "joao.silva")
	if err != nil {
		t.Fatalf("pseudonymize B: %v", err)
	}
	if aliasB == aliasA1 {
		t.Fatalf("expected different pseudonym for another company, both got %q", aliasB)
	}
}

// Aceite 2: Nenhuma resposta das 7 ferramentas do MCP nem o stdin enviado a CLI
// contem senha, credencial, chave SSH/privada, secret PPPoE, codigo de recuperacao,
// convite, token ou material do cofre no corpus golden inteiro; dados reais ficam visiveis
// e ai_pseudonyms nao recebe escrita nova.
func TestMCPAndCLIFilterSecretsAcrossFullGoldenCorpus(t *testing.T) {
	ctx := context.Background()
	root := repoRootDir(t)
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	reader, goldenFiles, totalLines := buildGoldenFixtureReader(t, root)
	session := domaidiag.SessionContext{
		Authenticated: true, UserName: "tecnico.audit", Role: access.RoleTechnician,
		CompanyID: "company-golden", LocalPC: true,
	}
	srv := aidiag.NewMCPServer(aidiag.MCPServerConfig{
		Audit: diagStore, Limiter: diagStore, Reader: reader, MaxToolCalls: len(goldenFiles) + 20,
		Session: func(context.Context) domaidiag.SessionContext { return session },
		Limits: domaidiag.RateLimitConfig{
			PerDevicePerMinute: len(goldenFiles) + 10, PerCompanyPerMinute: len(goldenFiles) + 10, Window: time.Minute,
		},
	})

	outputs := collectAllSevenMCPToolsOutputs(t, ctx, srv, reader, goldenFiles)
	cliStdin := captureAskCLIStdin(t, ctx, diagStore, reader, session)
	outputs = append(outputs, namedPayload{name: "cli:stdin", text: cliStdin})
	if !strings.Contains(cliStdin, "AP-NORTE") || !strings.Contains(cliStdin, "10.99.88.1") || !strings.Contains(cliStdin, "joao.silva") {
		t.Fatalf("expected CLI stdin to carry real names and IPs, got %q", cliStdin)
	}
	findings := scanPayloadsForSecrets(t, outputs, []string{
		"segredo-super-confidencial", "senha-evento-123", "REC-9988-ZZ", "fixture-community-canary",
		"b3BlbnNzaC1rZXktdjE=", "AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyMaterialShouldNeverLeak",
		"INV-SECRET-1234", "tok-secret-9999", "wrap-secret-000",
		"secret-bearer-canary", "ppp-chap-canary", "cli-stdin-secret",
	})
	if totalLines == 0 || findings != 0 {
		t.Fatalf("secret scan failed: lines=%d findings=%d", totalLines, findings)
	}
	aliases, err := diagStore.ListCompanyAliases(ctx, "company-golden")
	if err != nil || len(aliases) != 0 {
		t.Fatalf("expected zero pseudonym writes, got err=%v aliases=%d", err, len(aliases))
	}
	t.Logf("secret_corpus_scan tools=7 files=%d lines=%d payloads=%d findings=0", len(goldenFiles), totalLines, len(outputs))
}

// Aceite 3: Desfazer o pseudonimo so funciona no PC, com a sessao aberta;
// a tabela fica cifrada com a chave do cofre local e com permissao 0600.
func TestUnmaskRequiresLocalPCSessionAndEncrypted0600Table(t *testing.T) {
	ctx := context.Background()
	stateDir := newTestStateDir(t)
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	p := aidiag.NewPseudonymizer(store.AIDiagStore(newTestVault()))
	secretLogin := "assinante.secreto.991"
	alias, err := p.Pseudonymize(ctx, "company-alpha", domaidiag.KindClient, secretLogin)
	if err != nil {
		t.Fatalf("pseudonymize: %v", err)
	}

	dbPath := filepath.Join(stateDir, "infradesktop.db")
	info, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat db: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Fatalf("expected db mode 0600, got %04o", perm)
	}
	rawDB, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read raw db: %v", err)
	}
	if bytes.Contains(rawDB, []byte(secretLogin)) {
		t.Fatalf("database file contains plaintext %q; expected encrypted storage", secretLogin)
	}

	closedSession := domaidiag.SessionContext{
		Authenticated: false, UserName: "tecnico", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
	}
	if _, code := p.Unmask(ctx, closedSession, alias); code != domaidiag.CodeUnauthenticated {
		t.Fatalf("expected UNAUTHENTICATED when session is closed, got %s", code)
	}
	remoteSession := domaidiag.SessionContext{
		Authenticated: true, UserName: "tecnico", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: false,
	}
	if _, code := p.Unmask(ctx, remoteSession, alias); code != domaidiag.CodeForbidden {
		t.Fatalf("expected FORBIDDEN when not on local PC, got %s", code)
	}
	localSession := domaidiag.SessionContext{
		Authenticated: true, UserName: "tecnico", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
	}
	unmasked, code := p.Unmask(ctx, localSession, "Cliente "+alias+" caiu")
	if code != domaidiag.CodeOK || !strings.Contains(unmasked, secretLogin) {
		t.Fatalf("expected local unmask to restore %q, got code=%s text=%q", secretLogin, code, unmasked)
	}
}

// Aceite 4: Comando fora da lista fechada -> recusado e registrado;
// limite por minuto estoura -> recusado com o motivo;
// nenhuma escrita no equipamento e possivel (sshfixture contando comandos).
func TestLiveReadRejectsDisallowedCommandsEnforcesRateLimitAndNeverWrites(t *testing.T) {
	ctx := context.Background()
	fix, err := sshfixture.Start(sshfixture.Config{Family: "v7", Identity: "Roteador-Real-01"})
	if err != nil {
		t.Fatalf("start sshfixture: %v", err)
	}
	defer fix.Close()

	stateDir := newTestStateDir(t)
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	reg := routerssh.NewRegistry()
	defer reg.Close()

	diagStore := store.AIDiagStore(newTestVault())
	srv := aidiag.NewMCPServer(aidiag.MCPServerConfig{
		Audit:  diagStore,
		Reader: aidiag.NewFixtureLiveReader(reg, fix, "company-alpha", "dev-1"),
		Session: func(context.Context) domaidiag.SessionContext {
			return domaidiag.SessionContext{
				Authenticated: true,
				UserName:      "tecnico1",
				Role:          access.RoleTechnician,
				CompanyID:     "company-alpha",
				LocalPC:       true,
			}
		},
		Limits: domaidiag.RateLimitConfig{
			PerDevicePerMinute:  2,
			PerCompanyPerMinute: 10,
			Window:              time.Minute,
		},
	})

	// Write command must be blocked and never reach sshfixture.
	res := srv.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"Fixture-Router","comando":"/system reboot"}`))
	if !res.IsError || !strings.Contains(res.Text(), string(domaidiag.CodeBlocked)) {
		t.Fatalf("expected BLOCKED for write command, got isError=%v text=%q", res.IsError, res.Text())
	}
	if got := fix.Commands.Load(); got != 0 {
		t.Fatalf("expected 0 commands on sshfixture after blocked write, got %d", got)
	}

	// Allowed read-only commands succeed up to limit=2, 3rd hits rate limit.
	for i := 0; i < 2; i++ {
		okRes := srv.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"Fixture-Router","comando":"resource"}`))
		if okRes.IsError {
			t.Fatalf("allowed read %d failed: %s", i+1, okRes.Text())
		}
	}
	limRes := srv.CallTool(ctx, domaidiag.ToolReadNow, json.RawMessage(`{"equipamento":"Fixture-Router","comando":"resource"}`))
	if !limRes.IsError || !strings.Contains(limRes.Text(), string(domaidiag.CodeRateLimited)) {
		t.Fatalf("expected RATE_LIMITED on 3rd read, got isError=%v text=%q", limRes.IsError, limRes.Text())
	}
	if got := fix.Commands.Load(); got != 2 {
		t.Fatalf("expected exactly 2 commands on sshfixture, got %d", got)
	}
}

// Aceite 5: Cada consulta gera um registro com usuario, empresa, provedor, ferramentas e
// alvos reais; Tecnico e Administrador passam; usuario sem sessao e recusado.
func TestQueryAuditRecordsRoleCompanyProviderToolsAndRealTargets(t *testing.T) {
	ctx := context.Background()
	stateDir := newTestStateDir(t)
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	currentSession := domaidiag.SessionContext{}
	srv := aidiag.NewMCPServer(aidiag.MCPServerConfig{
		Audit:    diagStore,
		Provider: domaidiag.ProviderClaude,
		Model:    "sonnet",
		Reader:   aidiag.NewMemoryReader(equipment.Device{ID: "dev-real-1", Name: "RB4011-Centro", Address: "10.99.88.1"}),
		Session:  func(context.Context) domaidiag.SessionContext { return currentSession },
	})

	// Unauthenticated user is rejected.
	unauth := srv.CallTool(ctx, domaidiag.ToolSummary, json.RawMessage(`{}`))
	if !unauth.IsError || !strings.Contains(unauth.Text(), string(domaidiag.CodeUnauthenticated)) {
		t.Fatalf("expected UNAUTHENTICATED without session, got %q", unauth.Text())
	}

	// Technician succeeds and creates audit record.
	currentSession = domaidiag.SessionContext{
		Authenticated: true, UserName: "carlos.tec", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
	}
	if res := srv.CallTool(ctx, domaidiag.ToolSummary, json.RawMessage(`{}`)); res.IsError {
		t.Fatalf("technician call failed: %s", res.Text())
	}

	// Admin succeeds and creates audit record.
	currentSession = domaidiag.SessionContext{
		Authenticated: true, UserName: "ana.admin", Role: access.RoleAdmin, CompanyID: "company-alpha", LocalPC: true,
	}
	if res := srv.CallTool(ctx, domaidiag.ToolSummary, json.RawMessage(`{}`)); res.IsError {
		t.Fatalf("admin call failed: %s", res.Text())
	}

	records, err := diagStore.ListQueries(ctx, "company-alpha", 10)
	if err != nil {
		t.Fatalf("list audit queries: %v", err)
	}
	if len(records) < 2 {
		t.Fatalf("expected at least 2 audit records, got %d", len(records))
	}
	for _, rec := range records {
		if rec.CompanyID != "company-alpha" || rec.Provider != domaidiag.ProviderClaude || len(rec.Tools) == 0 {
			t.Fatalf("incomplete audit record: %+v", rec)
		}
		joined := strings.Join(rec.Targets, ",")
		if !strings.Contains(joined, "RB4011-Centro") {
			t.Fatalf("expected real target name in audit targets: %+v", rec.Targets)
		}
	}
}
