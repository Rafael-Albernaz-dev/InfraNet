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
)

func writeFakeCLI(t *testing.T, dir, name, script string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
}

func TestCLIConnectorIsolatesEnvUnmasksLocallyAndCleansTempDir(t *testing.T) {
	ctx := context.Background()
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	diagStore := store.AIDiagStore(newTestVault())
	pseudo := aidiag.NewPseudonymizer(diagStore)
	alias, err := pseudo.Pseudonymize(ctx, "company-alpha", domaidiag.KindClient, "carlos.pppoe")
	if err != nil {
		t.Fatalf("seed pseudonym: %v", err)
	}

	fakeBin := t.TempDir()
	captureFile := filepath.Join(t.TempDir(), "captured.txt")
	// Fake claude verifies API key is NOT inherited and returns a pseudonymized answer.
	writeFakeCLI(t, fakeBin, "claude", `
if [ -n "$ANTHROPIC_API_KEY" ]; then echo "LEAKED_API_KEY" >&2; exit 9; fi
printf '%s\n' "$@" > "`+captureFile+`"
printf '{"type":"result","subtype":"success","is_error":false,"result":"O cliente `+alias+` caiu por perda de sinal."}\n'
`)
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-should-never-leak")

	conn := aidiag.NewCLIConnector(pseudo, diagStore)
	resp, err := conn.Ask(ctx, aidiag.AskRequest{
		Provider:  domaidiag.ProviderClaude,
		Model:     "sonnet",
		Question:  "Por que carlos.pppoe (10.20.30.40) caiu hoje?",
		MCPBinary: "/usr/bin/infranet-ai-mcp",
		Session: domaidiag.SessionContext{
			Authenticated: true, UserName: "tec1", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
		},
		Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("ask claude failed: %v", err)
	}
	if !strings.Contains(resp.Pseudonymized, alias) || strings.Contains(resp.Pseudonymized, "carlos.pppoe") {
		t.Fatalf("expected pseudonymized answer to keep %s, got %q", alias, resp.Pseudonymized)
	}
	if !strings.Contains(resp.Answer, "carlos.pppoe") {
		t.Fatalf("expected local unmasked answer to restore carlos.pppoe, got %q", resp.Answer)
	}
	argsRaw, err := os.ReadFile(captureFile)
	if err != nil {
		t.Fatalf("read captured args: %v", err)
	}
	argsText := string(argsRaw)
	if !strings.Contains(argsText, "--strict-mcp-config") || !strings.Contains(argsText, "mcp__infranet-ai__*") {
		t.Fatalf("claude invocation missing strict MCP isolation flags: %s", argsText)
	}
}

func TestCLIConnectorMissingBinaryAndMissingAgyLoginReturnClearErrors(t *testing.T) {
	ctx := context.Background()
	conn := aidiag.NewCLIConnector(nil, nil)
	session := domaidiag.SessionContext{
		Authenticated: true, UserName: "tec1", Role: access.RoleTechnician, CompanyID: "company-alpha", LocalPC: true,
	}

	// Empty PATH: CLI binary missing must fail clearly without hanging.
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

	// Empty HOME: agy subscription login missing must fail clearly.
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

func TestCLIConnectorSupportsCodexAndAgyInPrivateHome(t *testing.T) {
	ctx := context.Background()
	fakeBin := t.TempDir()
	fakeHome := t.TempDir()
	agyDir := filepath.Join(fakeHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(agyDir, "bin"), 0700); err != nil {
		t.Fatalf("mkdir agy bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(agyDir, "antigravity-oauth-token"), []byte("tok"), 0600); err != nil {
		t.Fatalf("write oauth token: %v", err)
	}
	writeFakeCLI(t, fakeBin, "codex", `
if [ -n "$OPENAI_API_KEY" ]; then echo "LEAKED_OPENAI_KEY" >&2; exit 9; fi
if [ ! -f "$CODEX_HOME/config.toml" ]; then echo "MISSING_CONFIG" >&2; exit 8; fi
printf '{"type":"item.completed","item":{"type":"agent_message","text":"Resumo codex sobre equip-0001."}}\n'
`)
	writeFakeCLI(t, fakeBin, "agy", `
if [ -n "$GEMINI_API_KEY" ]; then echo "LEAKED_GEMINI_KEY" >&2; exit 9; fi
printf '{"event":"result","result":{"status":"SUCCESS","response":"Resumo agy sobre equip-0001."}}\n'
`)
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))
	t.Setenv("HOME", fakeHome)
	t.Setenv("OPENAI_API_KEY", "sk-should-never-leak")
	t.Setenv("GEMINI_API_KEY", "AIza-should-never-leak")

	conn := aidiag.NewCLIConnector(nil, nil)
	session := domaidiag.SessionContext{
		Authenticated: true, UserName: "adm1", Role: access.RoleAdmin, CompanyID: "company-alpha", LocalPC: true,
	}
	for _, prov := range []domaidiag.Provider{domaidiag.ProviderCodex, domaidiag.ProviderAgy} {
		resp, err := conn.Ask(ctx, aidiag.AskRequest{
			Provider: prov, Question: "o que mudou?", Session: session, Timeout: 10 * time.Second,
		})
		if err != nil {
			t.Fatalf("provider %s failed: %v", prov, err)
		}
		if !strings.Contains(resp.Answer, "equip-0001") {
			t.Fatalf("provider %s unexpected answer: %q", prov, resp.Answer)
		}
	}
}
