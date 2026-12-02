package aidiag_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

type stalledInventory struct{ *aidiag.MemoryReader }

func (stalledInventory) ListDevices(ctx context.Context, _ string) ([]equipment.Device, domaidiag.Code) {
	<-ctx.Done()
	return nil, domaidiag.CodeUnavailable
}

func TestPreparationTimesOutAndRecordsFailureBeforeStartingCLI(t *testing.T) {
	store, err := storage.Open(newTestStateDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	diag := store.AIDiagStore(newTestVault())
	marker := filepath.Join(t.TempDir(), "cli-started")
	bin := t.TempDir()
	writeFakeCLI(t, bin, "claude", "touch "+marker)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	connector := aidiag.NewCLIConnector(aidiag.NewPseudonymizer(diag), diag)
	const company = "company-test"
	start := time.Now()
	_, err = connector.Ask(t.Context(), aidiag.AskRequest{
		Session: domaidiag.SessionContext{
			Authenticated: true, LocalPC: true, CompanyID: company, Role: access.RoleAdmin, UserName: "fixture",
		},
		Provider: domaidiag.ProviderClaude, Reader: stalledInventory{aidiag.NewMemoryReader()},
		Question: "Quantos APs estão ativos?", Timeout: time.Second,
	})
	elapsed := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "Preparando os dados: passou de 10 s") || elapsed < 10*time.Second {
		t.Fatalf("expected own preparation deadline, got %s with %v", elapsed, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("provider ran before preparation finished")
	}
	records, err := diag.ListQueries(t.Context(), company, 10)
	if err != nil || len(records) != 1 || records[0].Reason != "Falhou na preparação dos dados" {
		t.Fatalf("expected preparation failure in history: %+v, %v", records, err)
	}
	t.Logf("preparation deadline and failure recorded in %s", elapsed)
}
