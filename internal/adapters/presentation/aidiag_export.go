package presentation

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"infradesktop/internal/adapters/aidiag"
)

func (a *App) CopyAIAnswer(profile, activation, id string) string {
	doc, code := a.answerDocument(profile, activation, id)
	if code != "OK" {
		return code
	}
	answer := doc.answer
	if strings.TrimSpace(answer) == "" || len(answer) > aidiag.MaxProviderOutput {
		return "INVALID_REQUEST"
	}
	a.mu.Lock()
	clip, ctx := a.clipboard, a.ctx
	a.mu.Unlock()
	if clip == nil || clip(ctx, answer) != nil {
		return "CLIPBOARD_UNAVAILABLE"
	}
	return "OK"
}

type aiDocument struct {
	question, scope, provider, model, answer string
	date                                     time.Time
}

func (a *App) answerDocument(profile, activation, id string) (aiDocument, string) {
	st := a.Status()
	if !matchesAnswerSession(st, profile, activation) {
		return aiDocument{}, "PROFILE_CHANGED"
	}
	a.aiDiag.mu.Lock()
	entry := a.aiDiag.jobs[id]
	if entry != nil && entry.profile == profile && entry.activation == activation && entry.job.State == "SUCCEEDED" {
		job, when := entry.job, entry.completed
		a.aiDiag.mu.Unlock()
		return aiDocument{
			question: aidiag.FilterSecrets(job.Question), scope: aidiag.FilterSecrets(answerScope(job.Scope)),
			provider: job.ProviderLbl, model: job.Model, answer: job.Answer, date: when,
		}, "OK"
	}
	a.aiDiag.mu.Unlock()
	history := a.AIHistory(profile, activation)
	if history.Code != "OK" {
		return aiDocument{}, history.Code
	}
	for _, row := range history.Items {
		if row.ID == id && row.Answer != "" {
			when, err := time.Parse(time.RFC3339, row.OccurredAt)
			if err != nil {
				return aiDocument{}, "INVALID_REQUEST"
			}
			return aiDocument{row.Question, row.Scope, row.ProviderLbl, row.Model, row.Answer, when.Local()}, "OK"
		}
	}
	return aiDocument{}, "INVALID_REQUEST"
}

func answerScope(scope string) string {
	if strings.HasPrefix(scope, "evento:") {
		// ignored: only the display label belongs in the document.
		if _, label, ok := strings.Cut(scope, "|"); ok {
			return label
		}
	}
	return scope
}

func matchesAnswerSession(st Result, profile, activation string) bool {
	return st.Code == "OK" && st.Authenticated && profile != "" && activation != "" && st.Profile == profile && st.Activation == activation
}

func (doc aiDocument) write(w io.Writer) string {
	ai := doc.provider
	if doc.model != "" {
		ai += " · " + doc.model
	}
	const header = "# Diagnóstico do InfraNet\n\n**Pergunta:** %s\n\n**Sobre:** %s\n\n" +
		"**IA:** %s\n\n**Data:** %s\n\n## Resposta\n\n%s"
	// ignored: a short write is reported through the writer error.
	_, err := fmt.Fprintf(w, header,
		doc.question, doc.scope, ai, doc.date.Format("02/01/2006 15:04:05"), doc.answer)
	if err != nil {
		return "EXPORT_UNAVAILABLE"
	}
	return "OK"
}

func (a *App) SaveAIAnswer(profile, activation, id string) string {
	a.mu.Lock()
	picker, ctx, generation := a.saveDialog, a.ctx, a.ppGeneration
	a.mu.Unlock()
	doc, code := a.answerDocument(profile, activation, id)
	if code != "OK" {
		return code
	}
	path, err := picker(ctx, saveDialogOptions{
		Title: "Salvar resposta da IA", DefaultFilename: "infranet-" + doc.date.Format("20060102-150405") + ".md",
		Filters: []fileFilter{{DisplayName: "Markdown", Pattern: "*.md"}},
	})
	if err != nil {
		return "EXPORT_UNAVAILABLE"
	}
	if path == "" {
		return "EXPORT_CANCELLED"
	}
	if filepath.Ext(path) == "" {
		path += ".md"
	}
	return writePPExportFile(path, ".md", doc.write, func(publish func() string) string {
		if !matchesAnswerSession(a.Status(), profile, activation) {
			return "PROFILE_CHANGED"
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.ppGeneration {
			return "PROFILE_CHANGED"
		}
		return publish()
	}, a.ppExportFS)
}
