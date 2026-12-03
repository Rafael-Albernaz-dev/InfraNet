package aidiag_test

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

type mcpProviderFixture struct {
	config string
	meta   string
	answer string
}

var mcpProviderFixtures = map[domaidiag.Provider]mcpProviderFixture{
	domaidiag.ProviderClaude: {
		config: "../claude-mcp.json",
		meta:   `{"claudecode/toolUseId":"toolu_fixture","progressToken":2}`,
		answer: `{"type":"result","subtype":"success","result":"Consulta concluída."}`,
	},
	domaidiag.ProviderCodex: {
		config: "../home/.codex/config.toml",
		meta:   `{"callId":"exec-fixture","x-codex-turn-metadata":{"sandbox_mode":"read-only"},"progressToken":1}`,
		answer: `{"type":"item.completed","item":{"type":"agent_message","text":"Consulta concluída."}}`,
	},
	domaidiag.ProviderAgy: {
		config: "../home/.gemini/antigravity-cli/mcp_config.json",
		meta:   `{"progressToken":4,"client.example/trace":"fixture"}`,
		answer: `{"event":"result","result":{"status":"SUCCESS","response":"Consulta concluída."}}`,
	},
}

func TestProviderMCPMetadataAndFailedCallsReachQuestionHistory(t *testing.T) {
	fakeBin := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fixtureBin := filepath.Join(fakeBin, "mcp-provider-fixture")
	if err := os.Symlink(exe, fixtureBin); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeBin+":"+os.Getenv("PATH"))
	setFakeAgyHome(t)
	for _, provider := range []domaidiag.Provider{domaidiag.ProviderClaude, domaidiag.ProviderCodex, domaidiag.ProviderAgy} {
		script := `exec "$(dirname "$0")/mcp-provider-fixture" -test.run '^TestMCPProviderFixtureProcess$' -- ` + string(provider)
		writeFakeCLI(t, fakeBin, string(provider), script)
		t.Run(string(provider), func(t *testing.T) { checkProviderMCPHistory(t, provider, fixtureBin) })
	}
}

func checkProviderMCPHistory(t *testing.T, provider domaidiag.Provider, fixtureBin string) {
	t.Helper()
	ctx := context.Background()
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	diagStore := store.AIDiagStore(newTestVault())
	reader := aidiag.NewMemoryReader(equipment.Device{ID: "dev-fixture", Name: "AP-FIXTURE", Address: "192.0.2.10"})
	reader.Events = []domaidiag.StoredEvent{{DeviceID: "dev-fixture", Kind: "fixture-event"}}
	session := domaidiag.SessionContext{
		Authenticated: true, UserName: "test-tech", Role: access.RoleTechnician, CompanyID: "company-fixture", LocalPC: true,
	}
	mcp := &aidiag.MCPServerConfig{
		Reader: reader, MaxToolCalls: 2, Session: func(context.Context) domaidiag.SessionContext { return session },
	}
	const queryID = "mcp-fixture"
	conn := aidiag.NewCLIConnector(nil, diagStore)
	_, err = conn.Ask(ctx, aidiag.AskRequest{
		QueryID: queryID, Provider: provider, Question: "O que ocorreu no AP-FIXTURE?", Session: session,
		Reader: reader, MCP: mcp, MCPBinary: fixtureBin, Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	records, err := diagStore.ListQueryReads(ctx, session.CompanyID, queryID)
	if err != nil || len(records) != 1 {
		t.Fatalf("histórico da pergunta: %v %+v", err, records)
	}
	steps := records[0].Steps
	wantErrors := []string{
		"eventos · erro INVALID_REQUEST", "eventos · erro INVALID_REQUEST", "saude_recursos · erro FORBIDDEN",
		"log_classificado · erro INVALID_REQUEST", "eventos · erro RATE_LIMITED",
	}
	if len(steps) != len(wantErrors)+1 || !strings.HasPrefix(steps[0], "eventos AP-FIXTURE · 3600 s · ") ||
		!slices.Equal(steps[1:], wantErrors) {
		t.Fatalf("esperava um sucesso e os erros %v no histórico, recebi %v", wantErrors, steps)
	}
}

func TestMCPProviderFixtureProcess(t *testing.T) {
	if flag.NArg() != 1 {
		return
	}
	provider := domaidiag.Provider(flag.Arg(0))
	fixture := mcpProviderFixtures[provider]
	if err := runFixtureMCPCalls(fixture); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(fixture.answer)
	os.Exit(0)
}

func fixtureMCPSocket(config string) (string, error) {
	raw, err := os.ReadFile(config)
	if err != nil {
		return "", err
	}
	var args []string
	if filepath.Ext(config) == ".toml" {
		// The Codex adapter writes bridge arguments as a JSON-compatible TOML string array.
		_, tail, _ := strings.Cut(string(raw), "\nargs = ")
		err = json.Unmarshal([]byte(tail), &args)
	} else {
		var file struct {
			Servers map[string]struct{ Args []string } `json:"mcpServers"`
		}
		err = json.Unmarshal(raw, &file)
		args = file.Servers["infranet-ai"].Args
	}
	if err != nil || len(args) != 2 || args[0] != aidiag.MCPBridgeFlag {
		return "", fmt.Errorf("configuração do bridge MCP inválida: %v", err)
	}
	return args[1], nil
}

func runFixtureMCPCalls(fixture mcpProviderFixture) error {
	socket, err := fixtureMCPSocket(fixture.config)
	if err != nil {
		return err
	}
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	dec := json.NewDecoder(conn)
	calls := []struct {
		params string
		want   string
		failed bool
	}{
		{`"name":"eventos","arguments":{"equipamento":"AP-FIXTURE","desde_segundos":3600}`, "fixture-event", false},
		{`"name":"eventos","arguments":{},"unexpected":true`, `"motivo":"Parametros invalidos"`, true},
		{`"name":"eventos","arguments":{"_meta":{}}`, `"motivo":"Argumentos invalidos"`, true},
		{`"name":"saude_recursos","arguments":{"empresa":"outra"}`, `"code":"FORBIDDEN"`, true},
		{`"name":"log_classificado","arguments":{"equipamento":"AP-INEXISTENTE"}`, `"motivo":"Equipamento nao encontrado"`, true},
		{`"name":"eventos","arguments":{}`, `"code":"RATE_LIMITED"`, true},
	}
	for i, call := range calls {
		_, err := fmt.Fprintf(conn, "{\"jsonrpc\":\"2.0\",\"id\":%d,\"method\":\"tools/call\",\"params\":{%s,\"_meta\":%s}}\n",
			i+1, call.params, fixture.meta)
		if err != nil {
			return err
		}
		var response struct{ Result aidiag.ToolResult }
		if err := dec.Decode(&response); err != nil {
			return err
		}
		if response.Result.IsError != call.failed || !strings.Contains(response.Result.Text(), call.want) {
			return fmt.Errorf("tools/call %d: esperava %s, recebi %s", i+1, call.want, response.Result.Text())
		}
	}
	return nil
}
