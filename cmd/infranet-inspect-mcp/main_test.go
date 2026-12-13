package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"infradesktop/internal/adapters/ipc"
)

func TestMCPDeniesLoginAndRawBeforeContactingDaemon(t *testing.T) {
	server := inspectServer{}
	for _, raw := range []string{
		`{"name":"login","arguments":{"password":"synthetic"}}`,
		`{"name":"probe","arguments":{"target":"test","probe":"identity","raw":true}}`,
		`{"name":"status","arguments":{"--raw":true}}`,
	} {
		if result := server.call(context.Background(), json.RawMessage(raw)); !result.IsError {
			t.Fatal("accepted operation outside the MCP catalog")
		}
	}
}

func TestMCPStdioListsReadOnlyToolsAndIgnoresNotifications(t *testing.T) {
	server := inspectServer{}
	in := strings.NewReader(`{"jsonrpc":"2.0","method":"initialize","id":1,"params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","method":"tools/list","id":2}
`)
	var out strings.Builder
	if err := server.serve(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	resp := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(resp) != 2 {
		t.Fatalf("expected two JSON-RPC lines, got %d", len(resp))
	}
	var listed struct {
		Result struct{ Tools []tool }
	}
	if err := json.Unmarshal([]byte(resp[1]), &listed); err != nil || len(listed.Result.Tools) != 13 {
		t.Fatal("invalid read-only MCP catalog", err)
	}
	hasExec, hasAtlas := false, false
	for _, listed := range listed.Result.Tools {
		if listed.Name == "exec" && listed.Annotations["readOnlyHint"] && len(listed.InputSchema.Required) == 2 {
			hasExec = true
		}
		if listed.Name == "atlas_preview" && listed.Annotations["readOnlyHint"] && len(listed.InputSchema.Required) == 0 {
			hasAtlas = true
		}
	}
	if !hasExec || !hasAtlas {
		t.Fatalf("missing expected read-only MCP tools: exec=%v atlas_preview=%v", hasExec, hasAtlas)
	}
}

func TestMCPAcceptsClientMetadataOutsideToolArguments(t *testing.T) {
	dir := t.TempDir()
	called := false
	server := inspectServer{client: func() *ipc.InspectClient {
		called = true
		return ipc.NewInspectReadOnlyClient(dir, dir, 0)
	}}
	server.call(context.Background(), json.RawMessage(
		`{"name":"status","arguments":{},"_meta":{"progressToken":"request-1"}}`))
	if !called {
		t.Fatal("protocol metadata prevented a valid tool call")
	}
}

func TestMCPReadToolIsLocalAndReadOnly(t *testing.T) {
	for _, listed := range inspectTools {
		if listed.Name == "read" {
			if !listed.Annotations["readOnlyHint"] || listed.Annotations["openWorldHint"] || len(listed.InputSchema.Required) != 2 {
				t.Fatalf("read tool contract: %+v", listed)
			}
			return
		}
	}
	t.Fatal("read tool missing")
}

func TestMCPReadRefusesScopesThatReachTheEquipment(t *testing.T) {
	for _, scope := range []string{"sessions", "radio", "config", "health", "unknown"} {
		res := localReadTool(context.Background(), nil, arguments{Target: "Conc", Scope: scope})
		if !res.IsError {
			t.Fatalf("scope %q reached the daemon through the agent tool", scope)
		}
	}
	if _, ok := validateTool("read", map[string]json.RawMessage{"target": json.RawMessage(`"Conc"`)}); ok {
		t.Fatal("read without scope was accepted")
	}
}
