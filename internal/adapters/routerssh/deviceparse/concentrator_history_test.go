package deviceparse_test

import (
	"os"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func TestConcentratorHistoryReadsUnnumberedRowsAndKeepsTimeWhenReported(t *testing.T) {
	tests := []struct {
		parser string
		file   string
		stamp  string
	}{
		{"history-v6", "testdata/concentrator_history_v6.golden", ""},
		{"history", "testdata/concentrator_history.golden", "2026-01-01 12:00:00"},
	}
	for _, tc := range tests {
		t.Run(tc.parser, func(t *testing.T) {
			raw, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			rows, code := deviceparse.ParseConcentratorOutput(tc.parser, string(raw), time.Time{})
			if code != equipment.OK || len(rows) != 2 {
				t.Fatalf("expected two history changes: %s, %d", code, len(rows))
			}
			first := rows[0].Conc.Fields
			if first["action"] != "address list entry added" || first["by"] != "operador-1" ||
				first["policy"] != "write" || first["undoable"] != "yes" || first["time"] != tc.stamp {
				t.Fatalf("unexpected heading or field values: %v", first)
			}
		})
	}
}
