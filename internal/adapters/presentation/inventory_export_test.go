package presentation

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInventoryExportSavesOnlyRequestedColumnsToAProtectedCSV(t *testing.T) {
	r := newOperationalRig(t)
	r.enrollDevice()
	dest := filepath.Join(r.root, "inventario.csv")
	r.app.saveDialog = func(_ context.Context, opts saveDialogOptions) (string, error) {
		if !strings.Contains(opts.Title, "dados identificáveis") {
			t.Fatal("missing identifiable data warning")
		}
		return dest, nil
	}
	if code := r.app.ExportInventory(r.profile, r.activation,
		[]string{"credential"}, [][]string{{"segredo-ficticio"}}); code != "INVALID_REQUEST" {
		t.Fatalf("credentials export returned %s", code)
	}
	if code := r.app.ExportInventory(r.profile, r.activation,
		[]string{"status", "equipment"}, [][]string{{"ONLINE", "=Equipamento sintético"}}); code != "OK" {
		t.Fatalf("export returned %s", code)
	}
	stat, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if stat.Mode().Perm() != 0600 {
		t.Fatalf("file permissions = %o", stat.Mode().Perm())
	}
	f, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := csv.NewReader(f).ReadAll()
	want := [][]string{{"Estado", "Equipamento"}, {"ONLINE", "'=Equipamento sintético"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("CSV = %v, error = %v", got, err)
	}
}
