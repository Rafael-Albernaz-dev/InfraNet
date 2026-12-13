package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestMCPReadOnlyCatalogExplainsUseAndBounds(t *testing.T) {
	for _, tool := range inspectTools {
		if !tool.Annotations["readOnlyHint"] || !strings.Contains(tool.Description, "Use para") ||
			toolBudget(tool.Name) <= 0 || toolBudget(tool.Name) > 40*time.Second {
			t.Errorf("%s lacks an explanation, read-only flag, or bounded deadline", tool.Name)
		}
	}
	if args, ok := validateTool("db_stats", nil); !ok || args != (arguments{}) {
		t.Fatal("expected db_stats to require no arguments")
	}
}

func TestMCPErrorsExplainTheFailureInWords(t *testing.T) {
	tests := []struct {
		result toolResult
		word   string
	}{
		{statusFailure(foundation.Unavailable), "daemon local está parado"},
		{resultCode(ipc.CollectorUnavailable), "VPN está ligada"},
		{resultCode(foundation.Invalid), "alvo existe no inventário"},
		{resultCode(foundation.Unauthenticated), "Faça login"},
		{resultCode(foundation.Deadline), "tempo limite"},
		{resultCode(foundation.Denied), "permissão"},
		{resultCode(foundation.ProfileChanged), "empresa"},
		{resultCode(foundation.Unavailable), "indisponível"},
		{resultCode(foundation.Version), "incompatíveis"},
		{resultCode(foundation.Busy), "ocupado"},
		{deviceReadFailure(equipment.RadioCodeDeadlineExceeded, ""), "equipamento não respondeu"},
		{deviceReadFailure(equipment.RadioCodeDeadlineExceeded, routerssh.InspectReasonConnect), "abertura da conexão SSH"},
		{deviceReadFailure(ipc.InspectCommandBlocked, ""), "fora da lista"},
		{deviceReadFailure(equipment.TrustRequired, ""), "chave SSH"},
		{deviceReadFailure(equipment.RadioCodeRemotePermissionDenied, ""), "recusou"},
		{deviceReadFailure(equipment.Invalid, ""), "transporte"},
		{deviceReadFailure(equipment.Partial, ""), "parte da leitura"},
	}
	for _, item := range tests {
		if !item.result.IsError || !strings.Contains(item.result.Content[0].Text, item.word) {
			t.Errorf("expected a useful error with %q, got %+v", item.word, item.result)
		}
	}
}

func deviceReadFailure(code equipment.Code, reason string) toolResult {
	report := ipc.InspectProbeReport{ProbeResult: &routerssh.ProbeResult{Code: code, Reason: reason}}
	return deviceReadResult(report, foundation.OK)
}

func TestMCPDBStatsReturnsOnlyCompanyAggregates(t *testing.T) {
	ctx := context.Background()
	// Use the local test daemon and exercise the normal authenticated MCP call.
	_, runtimeDir, sessionDir := startMCPAtlasTestDaemon(t, ctx)
	server := inspectServer{client: func() *ipc.InspectClient {
		return ipc.NewInspectClient(runtimeDir, sessionDir, "", uint32(os.Getuid()))
	}}
	out := server.call(ctx, json.RawMessage(`{"name":"db_stats","arguments":{}}`))
	if out.IsError || len(out.Content) != 1 {
		t.Fatalf("db_stats failed: %+v", out)
	}
	var result storage.DBStats
	if err := json.Unmarshal([]byte(out.Content[0].Text), &result); err != nil ||
		result.DatabaseBytes <= 0 || result.Tables["identity"].Rows != 1 {
		t.Fatalf("invalid MCP database aggregate: %v", err)
	}
	if strings.Contains(out.Content[0].Text, "Empresa Teste") {
		t.Fatal("MCP returned a stored company name")
	}
}
