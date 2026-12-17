package aidiag

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
)

func TestDiagnosticSessionShowsBlockAndLatestRates(t *testing.T) {
	rows := []equipment.PPRow{
		{Login: "alpha", State: "ONLINE", Address: "192.0.2.8", CatalogProfile: "Plano 10", Download: &equipment.PPRate{},
			Upload:  &equipment.PPRate{Min: 8, Max: 12},
			Context: &equipment.PPContext{DownloadLimit: "5000000", ProfileDownloadLimit: "10000000", UploadLimit: "1000000"}},
		{Login: "beta", State: "ONLINE", Address: "198.51.100.8", CatalogMissing: true},
	}
	pppoe.MarkBlocked(rows, []equipment.PPPEntry{{Kind: "pool", Name: "bloqueados", Ranges: "192.0.2.0/24"}})
	reader := NewMemoryReader()
	for i := range rows {
		row := &rows[i]
		reader.Sessions = append(reader.Sessions, sessionFromEntry(equipment.PPPEntry{
			Name: row.Login, State: row.State, Blocked: row.Blocked, Session: row,
		}))
	}
	srv := NewMCPServer(MCPServerConfig{Reader: reader})
	result, _, _, _ := srv.toolPPPoE(context.Background(), "test", toolArgs{})
	var payload struct{ Sessoes []map[string]json.RawMessage }
	if err := json.Unmarshal([]byte(result.Text()), &payload); err != nil || len(payload.Sessoes) != 2 {
		t.Fatal(result.Text())
	}
	check := func(i int, key, want string) {
		t.Helper()
		if got := string(payload.Sessoes[i][key]); got != want {
			t.Errorf("session %d %s = %s, want %s", i, key, got, want)
		}
	}
	check(0, "bloqueado", "true")
	check(0, "plano", `"Plano 10"`)
	check(0, "limite_download", `"5000000"`)
	check(0, "limite_upload", `"1000000"`)
	check(0, "limite_plano_download", `"10000000"`)
	check(0, "download_bps", `{"min":0,"max":0}`)
	check(0, "upload_bps", `{"min":8,"max":12}`)
	check(1, "bloqueado", "false")
	check(1, "plano", `"sem cadastro local no roteador"`)
	check(1, "download_bps", "null")
}

func TestDiagnosticPromptChecksBlockBeforeAttributingInstability(t *testing.T) {
	prompt := buildDiagnosticPrompt("rede", "Como está alpha?")
	for _, rule := range []string{"sessoes_pppoe", "bloqueado", "primeiro", "sem internet",
		"tráfego perto de zero", "queda ou instabilidade"} {
		if !strings.Contains(prompt, rule) {
			t.Errorf("missing %q", rule)
		}
	}
}
