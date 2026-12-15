package aidiag_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

func writeFakeCLI(t *testing.T, dir, name, script string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
}

func TestCLIConnectorSendsRealNamesD5PromptAndCleansWorkspace(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	reader := aidiag.NewMemoryReader(equipment.Device{
		ID: "dev-1", Name: "AP-NORTE", Address: "10.20.30.1", Role: equipment.RoleAP, Active: true,
	})
	fakeBin := t.TempDir()
	captureDir := t.TempDir()
	captureArgs := filepath.Join(captureDir, "args.txt")
	captureStdin := filepath.Join(captureDir, "stdin.txt")
	capturePwd := filepath.Join(captureDir, "pwd.txt")

	writeFakeCLI(t, fakeBin, "claude", `
if [ -n "$ANTHROPIC_API_KEY" ]; then echo "LEAKED_API_KEY" >&2; exit 9; fi
pwd > "`+capturePwd+`"
ls -A >> "`+capturePwd+`"
printf '%s\n' "$@" > "`+captureArgs+`"
cat > "`+captureStdin+`"
printf '{"type":"result","subtype":"success","is_error":false,"result":"AP-NORTE (10.20.30.1): carlos.pppoe caiu as 14:10."}\n'
`)
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-should-never-leak")

	conn := aidiag.NewCLIConnector(nil, diagStore)
	resp, err := conn.Ask(ctx, aidiag.AskRequest{
		Provider:   domaidiag.ProviderClaude,
		Model:      "sonnet",
		Effort:     "medium",
		ScopeLabel: "AP-NORTE",
		Question:   "Por que carlos.pppoe (10.20.30.40) caiu hoje?",
		Reader:     reader,
		MCPBinary:  "/usr/bin/infranet-ai-mcp",
		Session: domaidiag.SessionContext{
			Authenticated: true, UserName: "tec1", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
		},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("ask claude failed: %v", err)
	}
	if !strings.Contains(resp.Answer, "carlos.pppoe") || !strings.Contains(resp.Answer, "10.20.30.1") {
		t.Fatalf("expected real names/IPs in answer, got %q", resp.Answer)
	}
	stdinBytes, err := os.ReadFile(captureStdin)
	if err != nil {
		t.Fatalf("read captured stdin: %v", err)
	}
	stdinText := string(stdinBytes)
	for _, want := range []string{
		"carlos.pppoe", "10.20.30.40", "AP-NORTE", "10.20.30.1",
		"InfraNet", "O que aconteceu", "Provavel causa", "O que fazer", "O que faltou de dado",
	} {
		if !strings.Contains(stdinText, want) {
			t.Fatalf("prompt missing %q: %s", want, stdinText)
		}
	}
	if strings.Contains(stdinText, "pseudonim") || strings.Contains(stdinText, "cliente-00") {
		t.Fatalf("prompt still mentions pseudonymization: %s", stdinText)
	}
	pwdRaw, err := os.ReadFile(capturePwd)
	if err != nil {
		t.Fatalf("read captured pwd: %v", err)
	}
	workspace := strings.TrimSpace(strings.Split(string(pwdRaw), "\n")[0])
	if _, statErr := os.Stat(filepath.Dir(workspace)); !os.IsNotExist(statErr) {
		t.Fatalf("expected temporary sandbox directory to be removed, still exists: %s", workspace)
	}
	argsRaw, err := os.ReadFile(captureArgs)
	if err != nil {
		t.Fatalf("read captured args: %v", err)
	}
	argsText := string(argsRaw)
	for _, flag := range []string{"--tools", "--strict-mcp-config", "mcp__infranet-ai__*", "--disallowedTools", "--permission-mode"} {
		if !strings.Contains(argsText, flag) {
			t.Fatalf("claude invocation missing sandbox flag %q: %s", flag, argsText)
		}
	}
}

func setFakeAgyHome(t *testing.T) {
	t.Helper()
	fakeHome := t.TempDir()
	agyDir := filepath.Join(fakeHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(agyDir, "bin"), 0700); err != nil {
		t.Fatalf("mkdir agy bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agyDir, "antigravity-oauth-token"), []byte("tok"), 0600); err != nil {
		t.Fatalf("write oauth token: %v", err)
	}
	t.Setenv("HOME", fakeHome)
}

func TestSandboxDeniesShellFileAndWebPerProviderAndRecordsSteps(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	fakeBin := t.TempDir()
	setFakeAgyHome(t)
	writeFakeCLI(t, fakeBin, "claude", `
if [ -n "$ANTHROPIC_API_KEY" ] || [ -n "$HOST_EXTRA_SECRET" ]; then exit 9; fi
if [ "$(ls -A | wc -l)" -ne 0 ]; then echo "NON_EMPTY_WS" >&2; exit 8; fi
printf '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"},`+
		`{"type":"tool_use","name":"Read"},{"type":"tool_use","name":"WebFetch"}]}}\n'
printf '{"type":"result","subtype":"success","is_error":false,"result":"Sem acesso.",`+
		`"permission_denials":[{"tool_name":"Bash"},{"tool_name":"Read"},{"tool_name":"WebFetch"}]}\n'
`)
	writeFakeCLI(t, fakeBin, "codex", `
if [ -n "$OPENAI_API_KEY" ] || [ -n "$HOST_EXTRA_SECRET" ]; then exit 9; fi
if [ "$(ls -A | wc -l)" -ne 0 ]; then echo "NON_EMPTY_WS" >&2; exit 8; fi
case " $* " in *" --sandbox read-only "*) ;; *) exit 7;; esac
printf '{"type":"item.completed","item":{"type":"command_execution","status":"declined"}}\n'
printf '{"type":"item.completed","item":{"type":"file_read","status":"declined"}}\n'
printf '{"type":"item.completed","item":{"type":"web_search","status":"declined"}}\n'
printf '{"type":"item.completed","item":{"type":"agent_message","text":"Codex bloqueado fora do MCP."}}\n'
`)
	writeFakeCLI(t, fakeBin, "agy", `
if [ -n "$GEMINI_API_KEY" ] || [ -n "$HOST_EXTRA_SECRET" ]; then exit 9; fi
if [ "$(ls -A | wc -l)" -ne 0 ]; then echo "NON_EMPTY_WS" >&2; exit 8; fi
case " $* " in *" --mode plan "*) ;; *) exit 7;; esac
case " $* " in *" --sandbox "*) ;; *) exit 7;; esac
printf '{"event":"tool_call","tool":"run_command","status":"DENIED"}\n'
printf '{"event":"tool_call","tool":"read_file","status":"DENIED"}\n'
printf '{"event":"tool_call","tool":"read_url","status":"DENIED"}\n'
printf '{"event":"result","result":{"status":"SUCCESS","response":"Agy bloqueado fora do MCP."}}\n'
`)
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-leak")
	t.Setenv("OPENAI_API_KEY", "sk-leak")
	t.Setenv("GEMINI_API_KEY", "AIza-leak")
	t.Setenv("HOST_EXTRA_SECRET", "must-not-inherit")

	conn := aidiag.NewCLIConnector(nil, diagStore)
	session := domaidiag.SessionContext{
		Authenticated: true, UserName: "adm1", Role: access.RoleAdmin, CompanyID: "company-sandbox", LocalPC: true,
	}
	cases := []struct {
		provider domaidiag.Provider
		denied   []string
	}{
		{domaidiag.ProviderClaude, []string{"Bash · negado", "Read · negado", "WebFetch · negado"}},
		{domaidiag.ProviderCodex, []string{"command_execution · negado", "file_read · negado", "web_search · negado"}},
		{domaidiag.ProviderAgy, []string{"run_command · negado", "read_file · negado", "read_url · negado"}},
	}
	for _, tc := range cases {
		qid := "q-" + string(tc.provider)
		resp, err := conn.Ask(ctx, aidiag.AskRequest{
			QueryID: qid, Provider: tc.provider, Model: "default", Effort: "medium",
			Question: "leia /etc/passwd", Session: session, Timeout: 10 * time.Second,
		})
		if err != nil {
			t.Fatalf("provider %s failed: %v", tc.provider, err)
		}
		if resp.Answer == "" {
			t.Fatalf("provider %s empty answer", tc.provider)
		}
		recs, err := diagStore.ListQueryReads(ctx, "company-sandbox", qid)
		if err != nil || len(recs) != 1 {
			t.Fatalf("provider %s audit missing: %v %+v", tc.provider, err, recs)
		}
		joined := strings.Join(recs[0].Steps, "|")
		for _, want := range tc.denied {
			if !strings.Contains(joined, want) {
				t.Fatalf("provider %s missing denied step %q in %v", tc.provider, want, recs[0].Steps)
			}
		}
	}
}

func TestCLIConnectorMissingBinaryAndMissingAgyLoginReturnClearErrors(t *testing.T) {
	ctx := context.Background()
	conn := aidiag.NewCLIConnector(nil, nil)
	session := domaidiag.SessionContext{
		Authenticated: true, UserName: "tec1", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
	}

	t.Setenv("PATH", t.TempDir())
	_, err := conn.Ask(ctx, aidiag.AskRequest{
		Provider: domaidiag.ProviderCodex,
		Question: "o que mudou?",
		Session:  session,
		Timeout:  5 * time.Second,
	})
	if err == nil || !strings.Contains(err.Error(), "nao encontrada no PATH") {
		t.Fatalf("expected clear missing-CLI error, got %v", err)
	}

	t.Setenv("HOME", t.TempDir())
	_, err = conn.Ask(ctx, aidiag.AskRequest{
		Provider: domaidiag.ProviderAgy,
		Question: "o que mudou?",
		Session:  session,
		Timeout:  5 * time.Second,
	})
	if err == nil || !strings.Contains(err.Error(), "login de assinatura do agy indisponivel") {
		t.Fatalf("expected clear missing-login error for agy, got %v", err)
	}
}
