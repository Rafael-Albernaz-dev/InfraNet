package storage

// Aceite de Claude da L12-IA-C3 (03/12/2026). Copiar sem edição para
// internal/adapters/storage/. Decisão do usuário (03/12): sem pseudonimização;
// o histórico guarda a pergunta e a resposta reais para reabrir a conversa.
// Dados sintéticos.

import (
	"context"
	"slices"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
)

const c3Company = "0c3a0000-0000-4000-8000-000000000003"

func c3Store(t *testing.T) *AIDiagStore {
	t.Helper()
	st, err := Open(privateDir(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st.AIDiagStore(nil)
}

func TestC3HistoryKeepsRealQuestionAnswerAndSteps(t *testing.T) {
	ai := c3Store(t)
	at := time.Date(2026, 12, 3, 14, 10, 0, 0, time.UTC)
	rec := aidiag.AuditRecord{
		QueryID: "q-c3-1", UserName: "admin-01", UserRole: access.RoleAdmin, CompanyID: c3Company,
		Provider: aidiag.ProviderClaude, Model: "sonnet", Effort: "medium",
		ScopeLabel: "AP Norte", Question: "O que aconteceu com o AP Norte nas últimas 24 h?",
		Answer:     "O AP Norte (192.0.2.10) caiu às 14:10 e voltou às 14:12; 18 clientes reconectaram.",
		Steps:      []string{"eventos AP Norte · 0,4 s", "sessões AP Norte · 0,6 s"},
		DurationMS: 21000, Status: aidiag.CodeOK, CreatedAt: at,
	}
	if err := ai.RecordQuery(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	got, err := ai.ListQueries(context.Background(), c3Company, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("list: %v %d", err, len(got))
	}
	g := got[0]
	if g.Question != rec.Question || g.Answer != rec.Answer || g.Effort != rec.Effort {
		t.Fatalf("history lost the real conversation: %+v", g)
	}
	if !slices.Equal(g.Steps, rec.Steps) || g.Provider != rec.Provider || g.Model != rec.Model {
		t.Fatalf("history lost steps or the AI that answered: %+v", g)
	}
}

func TestC3OldRowWithoutAnswerStillListed(t *testing.T) {
	ai := c3Store(t)
	_, err := ai.store.db.Exec(`INSERT INTO ai_query_audit(
		id,query_id,user_name,user_role,company_id,provider,model,tools_json,targets_json,
		scope_label,question_masked,duration_ms,status,reason,created_at
	) VALUES('old-1','q-old','admin-01','admin',?,'claude','sonnet','[]','[]','AP Norte',
		'O que aconteceu com cliente-0007?',9000,'OK','','2026-12-02T10:00:00Z')`, c3Company)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ai.ListQueries(context.Background(), c3Company, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("list: %v %d", err, len(got))
	}
	if got[0].Question != "O que aconteceu com cliente-0007?" || got[0].Answer != "" {
		t.Fatalf("old row must keep its question and have no answer: %+v", got[0])
	}
}
