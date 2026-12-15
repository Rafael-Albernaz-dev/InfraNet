package presentation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
)

func TestAIAnswerExportRequiresDialogAndPreservesMarkdown(t *testing.T) {
	_, store := newTestAIDiagStore(t)
	seedHistoryTestQueries(t, store)
	app := newApp(stubAIIPC{name: "tecnico-02", profile: "company-alpha", role: string(access.RoleTechnician), store: store})
	answer := strings.Repeat("## Sinal\n\n**OK**\n", 80)
	app.putAIJob("active-answer", &aiRunningJob{profile: "company-alpha", activation: "act-1", completed: time.Now(),
		job: AIAskJob{State: "SUCCEEDED", ProviderLbl: "Codex", Scope: "AP-A", Question: "Sinal?", Answer: answer}})
	var copied string
	app.clipboard = func(_ context.Context, text string) error { copied = text; return nil }
	if app.CopyAIAnswer("company-alpha", "act-1", "active-answer") != "OK" || copied != answer {
		t.Fatal("copy truncated Markdown")
	}
	dir := t.TempDir()
	path := ""
	calls := 0
	app.saveDialog = func(_ context.Context, opts saveDialogOptions) (string, error) {
		calls++
		if filepath.Ext(opts.DefaultFilename) != ".md" || opts.Filters[0].Pattern != "*.md" {
			t.Fatal("unexpected save dialog")
		}
		return path, nil
	}
	save := func(id string) string { return app.SaveAIAnswer("company-alpha", "act-1", id) }
	if save("q-admin-01") != "INVALID_REQUEST" || calls != 0 {
		t.Fatal("other user's answer reached dialog")
	}
	if save("active-answer") != "EXPORT_CANCELLED" || calls != 1 {
		t.Fatal("cancel did not stop publication")
	}
	for _, test := range []exportCase{
		{"active-answer", "AP-A", "Sinal?", "Codex", answer},
		{"q-tecnico-02", "AP-NORTE", "pergunta de tecnico-02", "Claude Code", "resposta real para tecnico-02"},
	} {
		path = filepath.Join(dir, test.id+".md")
		if code := save(test.id); code != "OK" {
			t.Fatal(code)
		}
		checkDocument(t, path, test)
		if app.CopyAIAnswer("company-alpha", "act-1", test.id) != "OK" || copied != test.answer {
			t.Fatal("wrong clipboard content")
		}
	}
	if calls != 3 {
		t.Fatal("each save must ask for a destination")
	}
}

type exportCase struct{ id, scope, question, provider, answer string }

func checkDocument(t *testing.T, path string, test exportCase) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	header, body, ok := strings.Cut(string(raw), "## Resposta\n\n")
	if !ok || body != test.answer {
		t.Fatal("Markdown changed")
	}
	for _, want := range []string{test.scope, test.question, test.provider, "**Data:**"} {
		if !strings.Contains(header, want) {
			t.Fatalf("missing %s", want)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("export must be private")
	}
}
