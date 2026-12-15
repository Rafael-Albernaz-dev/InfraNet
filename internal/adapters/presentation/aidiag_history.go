package presentation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
)

func (a *App) AIHistory(profile, activation string) AIHistoryResult {
	st := a.Status()
	if st.Code != "OK" || !st.Authenticated || profile == "" || st.Profile != profile {
		return AIHistoryResult{Code: "UNAUTHENTICATED", Error: "sessão não autenticada", Items: []AIHistoryItem{}}
	}
	if activation != "" && activation != st.Activation {
		return AIHistoryResult{Code: "PROFILE_CHANGED", Error: "a empresa aberta mudou"}
	}
	if activation == "" {
		activation = st.Activation
	}
	diagStore := a.aiDiagStore(profile, activation)
	records, err := diagStore.ListQueries(context.Background(), profile, 100)
	if err != nil {
		return AIHistoryResult{Code: "UNAVAILABLE", Error: err.Error(), Items: []AIHistoryItem{}}
	}
	session := sessionFromStatus(st, profile)
	pseudo := aidiag.NewPseudonymizer(diagStore)
	return AIHistoryResult{Code: "OK", Items: buildHistoryItems(records, session, pseudo)}
}

func buildHistoryItems(
	records []domaidiag.AuditRecord, session domaidiag.SessionContext,
	pseudo *aidiag.Pseudonymizer,
) []AIHistoryItem {
	// ListQueries already contains the tool audit rows, newest first. Group them
	// locally instead of validating a new collector snapshot for every question.
	reads := make(map[string][]domaidiag.AuditRecord)
	for i := len(records) - 1; i >= 0; i-- {
		rec := records[i]
		if rec.QueryID != "" && (session.Role != access.RoleTechnician || rec.UserName == session.UserName) {
			reads[rec.QueryID] = append(reads[rec.QueryID], rec)
		}
	}
	items := make([]AIHistoryItem, 0, len(records))
	for _, rec := range records {
		if len(rec.Tools) == 1 && rec.Tools[0] == "ask" {
			if session.Role == access.RoleTechnician && rec.UserName != session.UserName {
				continue
			}
			items = append(items, formatHistoryRow(rec, session, pseudo, reads))
		}
	}
	return items
}

func formatHistoryRow(
	rec domaidiag.AuditRecord, session domaidiag.SessionContext,
	pseudo *aidiag.Pseudonymizer, reads map[string][]domaidiag.AuditRecord,
) AIHistoryItem {
	scope := rec.ScopeLabel
	if scope == "" {
		scope = "Toda a empresa"
	}
	question := rec.Question
	if question == "" {
		question = rec.QuestionMasked
	}
	if pseudo != nil && rec.Answer == "" && rec.QuestionMasked != "" && question == rec.QuestionMasked {
		if unmasked, code := pseudo.Unmask(context.Background(), session, scope); code == domaidiag.CodeOK {
			scope = unmasked
		}
		if unmasked, code := pseudo.Unmask(context.Background(), session, question); code == domaidiag.CodeOK {
			question = unmasked
		}
	}
	elapsedSec := int(max(1, rec.DurationMS/1000))
	dur := fmt.Sprintf("%d s", elapsedSec)
	if rec.Status == domaidiag.CodeCancelled {
		dur = "cancelada"
		elapsedSec = 0
	}
	queryID := rec.QueryID
	if queryID == "" {
		queryID = rec.ID
	}
	whatRead := summarizeReads(reads[queryID])
	return AIHistoryItem{
		ID:          rec.ID,
		When:        rec.CreatedAt.Local().Format("02/01 15:04"),
		Who:         rec.UserName,
		AI:          providerDisplayName(rec.Provider),
		Provider:    string(rec.Provider),
		ProviderLbl: bindingProviderDisplayName(rec.Provider),
		Model:       rec.Model,
		Effort:      rec.Effort,
		Scope:       scope,
		Question:    question,
		Answer:      rec.Answer,
		Steps:       rec.Steps,
		WhatRead:    whatRead,
		Duration:    dur,
		ElapsedSec:  elapsedSec,
		Status:      string(rec.Status),
		Result:      historyOutcome(rec),
		OccurredAt:  rec.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func historyOutcome(rec domaidiag.AuditRecord) string {
	switch rec.Status {
	case domaidiag.CodeOK:
		return "Respondida"
	case domaidiag.CodeCancelled:
		return "Cancelada"
	default:
		if strings.HasPrefix(rec.Reason, "Falhou na ") {
			return rec.Reason
		}
		return "Falhou na consulta"
	}
}

func summarizeQueryReads(
	ctx context.Context, store domaidiag.AuditStore, companyID, queryID string,
) string {
	if store == nil || strings.TrimSpace(queryID) == "" {
		return "somente leitura via MCP"
	}
	records, err := store.ListQueryReads(ctx, companyID, queryID)
	if err != nil {
		return "leituras indisponíveis"
	}
	return summarizeReads(records)
}

func summarizeReads(records []domaidiag.AuditRecord) string {
	var parts []string
	liveCount := 0
	for _, rec := range records {
		for _, t := range rec.Tools {
			if t == "ask" {
				continue
			}
			if t == string(domaidiag.ToolReadNow) {
				liveCount++
				continue
			}
			parts = append(parts, t)
		}
	}
	if liveCount > 0 {
		parts = append(parts, fmt.Sprintf("leitura agora %d×", liveCount))
	}
	if len(parts) == 0 {
		return "somente leitura via MCP"
	}
	return strings.Join(parts, " · ")
}

func (a *App) auditFailure(id, message string) func(error) {
	return func(err error) {
		a.aiDiag.mu.Lock()
		defer a.aiDiag.mu.Unlock()
		if entry := a.aiDiag.jobs[id]; entry != nil {
			entry.job.HistoryError = message + ": " + err.Error() + "."
		}
	}
}
