package atlassync

// Aceite de Claude da L-ATLAS-2 (02/12/2026). Copiar sem edição para
// internal/modules/atlassync/. Base: contrato v1 revisão 2 (§2 assinatura,
// §3 sessão e equipamento, §4 erros, §5 lista proibida) e Grill da reanálise
// SR-R0/SR-R1. Todos os dados são sintéticos.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"slices"
	"testing"
	"time"
)

func l2Hash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestL2SigningInputMatchesContract(t *testing.T) {
	got := string(SigningInput("POST", "/v1/sync", "key_1", "2026-12-02T15:00:00Z", "bm9uY2U", "ab12"))
	want := "ATLAS-REDE-V1\nPOST\n/v1/sync\nkey_1\n2026-12-02T15:00:00Z\nbm9uY2U\nab12"
	if got != want {
		t.Fatalf("signing input:\n got %q\nwant %q", got, want)
	}
}

func TestL2EnrollProofInputMatchesContract(t *testing.T) {
	invite := l2Hash("atlasci_pref_segredo")
	got := string(EnrollProofInput(invite, "UHViS2V5"))
	want := "ATLAS-REDE-ENROLL-V1\n" + invite + "\nUHViS2V5"
	if got != want {
		t.Fatalf("enroll proof input:\n got %q\nwant %q", got, want)
	}
}

type l2Case struct {
	name       string
	status     int
	retryAfter string
	next       int
	attempt    int
	kind       ReactionKind
	after      time.Duration
	state      string
}

func l2Cases() []l2Case {
	return []l2Case{
		{"200 respeita next_call_after_s", 200, "", 30, 1, ReactNext, 30 * time.Second, "OK"},
		{"200 sem valor usa 10 s", 200, "", 0, 1, ReactNext, 10 * time.Second, "OK"},
		{"200 acima de 300 s é limitado", 200, "", 9000, 1, ReactNext, 300 * time.Second, "OK"},
		{"400 descarta o lote", 400, "", 0, 1, ReactDrop, 10 * time.Second, "ERRO_CONTRATO"},
		{"422 descarta o lote", 422, "", 0, 1, ReactDrop, 10 * time.Second, "ERRO_CONTRATO"},
		{"413 descarta o lote", 413, "", 0, 1, ReactDrop, 10 * time.Second, "ERRO_CONTRATO"},
		{"426 para", 426, "", 0, 1, ReactStop, 0, "VERSAO"},
		{"403 para (revogado)", 403, "", 0, 1, ReactStop, 0, "REVOGADO"},
		{"401 tenta com espera", 401, "", 0, 3, ReactRetry, 40 * time.Second, "AUTENTICACAO"},
		{"409 tenta com nonce novo", 409, "", 0, 1, ReactRetry, 10 * time.Second, "REPLAY"},
		{"429 segue o Retry-After", 429, "120", 0, 1, ReactRetry, 120 * time.Second, "LIMITE"},
		{"429 sem Retry-After usa 60 s", 429, "", 0, 1, ReactRetry, 60 * time.Second, "LIMITE"},
		{"429 limita a 1 h", 429, "99999", 0, 1, ReactRetry, time.Hour, "LIMITE"},
		{"503 guarda e espera", 503, "", 0, 2, ReactRetry, 20 * time.Second, "ATLAS_FORA"},
		{"rede fora (status 0)", 0, "", 0, 1, ReactRetry, 10 * time.Second, "ATLAS_FORA"},
		{"espera máxima de 5 min", 503, "", 0, 20, ReactRetry, 5 * time.Minute, "ATLAS_FORA"},
	}
}

func TestL2ClassifyResponseTable(t *testing.T) {
	for _, c := range l2Cases() {
		got := ClassifyResponse(c.status, c.retryAfter, c.next, c.attempt)
		if got.Kind != c.kind || got.After != c.after || got.State != c.state {
			t.Errorf("%s: got %+v, want kind=%s after=%s state=%s", c.name, got, c.kind, c.after, c.state)
		}
	}
}

func TestL2OutboxKeepsLastSnapshotAndPrunesEventsAfter7Days(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	o := NewOutbox()
	o.PutSessions(SessionsSnapshot{SnapshotID: "snap_a", ObservedAt: "2026-12-09T11:58:00Z", Part: 1, Parts: 1})
	o.PutSessions(SessionsSnapshot{SnapshotID: "snap_b", ObservedAt: "2026-12-09T11:59:00Z", Part: 1, Parts: 1})
	o.AddEvents([]EventItem{
		{EventID: "old", StartedAt: "2026-12-01T11:00:00Z"},
		{EventID: "new", StartedAt: "2026-12-08T11:00:00Z"},
		{EventID: "new", StartedAt: "2026-12-08T11:00:00Z"},
	})
	sessions, events := o.Pending(now)
	if sessions == nil || sessions.SnapshotID != "snap_b" {
		t.Fatalf("only the last snapshot must stay, got %+v", sessions)
	}
	if len(events) != 1 || events[0].EventID != "new" {
		t.Fatalf("events older than 7 days are dropped and duplicates merged, got %+v", events)
	}
}

func l2Source() SourceData {
	return SourceData{
		Devices: []DeviceRecord{{
			Device: equipment.Device{
				ID: "dev_conc", Name: "Conc-01", Address: "192.0.2.1", Port: 22, Active: true,
				Role: equipment.RoleConcentrator, Note: "segredo local", Fingerprint: "SHA256:abc",
			},
			BaseRole: equipment.RoleConcentrator, PresenceState: "ONLINE",
		}},
		ConcentratorSessions: []ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc", ObservedAt: "2026-12-02T14:59:30Z",
			Rows: []equipment.PPRow{{
				Login: "02:00:00:00:00:09", Address: "198.51.100.10", Caller: "02:00:00:00:00:02",
				State: "ONLINE", Uptime: equipment.PPInterval{Known: true, Min: int64(time.Hour)},
			}},
		}},
	}
}

func l2PreviewDoc(t *testing.T) map[string]any {
	t.Helper()
	result, err := BuildPreview(time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC), l2Source(), l2Hash, nil)
	if err != nil || len(result.Payloads) != 1 {
		t.Fatalf("preview: err=%v payloads=%d", err, len(result.Payloads))
	}
	raw, err := json.Marshal(result.Payloads[0])
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestL2Revision2SessionFieldsAndLoginUnfiltered(t *testing.T) {
	doc := l2PreviewDoc(t)
	items := doc["sessions_snapshot"].(map[string]any)["items"].([]any)
	s := items[0].(map[string]any)
	if s["login"] != "02:00:00:00:00:09" {
		t.Fatalf("login must go up whole (SR-R0), got %v", s["login"])
	}
	if s["ip_address"] != "198.51.100.10" || s["caller_id"] != "02:00:00:00:00:02" {
		t.Fatalf("ip_address and caller_id must go up (SR-R1), got %v / %v", s["ip_address"], s["caller_id"])
	}
	if s["observed_at"] != "2026-12-02T14:59:30Z" {
		t.Fatalf("observed_at per session = concentrator reading (SR-R2), got %v", s["observed_at"])
	}
	eq := doc["inventory_snapshot"].(map[string]any)["equipment"].([]any)[0].(map[string]any)
	if eq["management_address"] != "192.0.2.1" {
		t.Fatalf("management_address must go up (SR-R1), got %v", eq["management_address"])
	}
	for _, k := range []string{"port", "note", "fingerprint", "mac_equipment"} {
		if _, ok := eq[k]; ok {
			t.Fatalf("equipment must not carry %q", k)
		}
	}
}

func TestL2Revision2ForbiddenKeys(t *testing.T) {
	got := ForbiddenKeys()
	want := []string{"password", "secret", "token", "credential", "private_key", "mac_equipment", "port"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("forbidden keys (rev. 2): got %v want %v", got, want)
	}
}
