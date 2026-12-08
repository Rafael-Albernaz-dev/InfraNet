package aidiag

import (
	"testing"
	"time"
)

func TestMCPWindowResolutionAndBounds(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	if got := resolveWindowSince(toolArgs{Janela: "7d"}, now); got != 7*24*time.Hour {
		t.Fatalf("7d window want 168h, got %s", got)
	}
	if got := resolveWindowSince(toolArgs{Janela: "30d"}, now); got != 30*24*time.Hour {
		t.Fatalf("30d window want 720h, got %s", got)
	}
	from := now.Add(-2 * time.Hour).Unix()
	to := now.Add(-1 * time.Hour).Unix()
	if got := resolveWindowSince(toolArgs{InicioUnix: from, FimUnix: to}, now); got != 2*time.Hour {
		t.Fatalf("inicio_unix want 2h, got %s", got)
	}
	if withinWindowBounds(now.Add(-3*time.Hour).Format(time.RFC3339), from, to) {
		t.Fatal("timestamp before inicio_unix must be excluded")
	}
	if !withinWindowBounds(now.Add(-90*time.Minute).Format(time.RFC3339), from, to) {
		t.Fatal("timestamp inside [inicio_unix, fim_unix] must be included")
	}
	if withinWindowBounds(now.Add(-30*time.Minute).Format(time.RFC3339), from, to) {
		t.Fatal("timestamp after fim_unix must be excluded")
	}
}
