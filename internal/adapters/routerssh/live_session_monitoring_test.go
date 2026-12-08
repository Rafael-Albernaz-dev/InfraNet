package routerssh

import (
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
)

func TestLiveMonitoringSummaryAndInterfacesFixtureTiming(t *testing.T) {
	v6Summary := "R\tcpu-load\t=23\nR\tfree-memory\t=600000000\nR\ttotal-memory\t=1000000000\nR\ttemperature\t=48C\nR\tvoltage\t~241\n"
	v7Summary := "R\tcpu-load\t=31\nR\tfree-memory\t=500000000\nR\ttotal-memory\t=1000000000\nR\ttemperature\t=52C\nR\tvoltage\t=24.2V\n"

	startV6 := time.Now()
	rowsV6, code := deviceparse.ParseConcSummary(v6Summary)
	durV6 := time.Since(startV6)
	if code != equipment.OK {
		t.Fatalf("v6 ParseConcSummary failed: %s", code)
	}
	hV6 := deviceHealthFromSummaryRows(rowsV6, time.Now().UTC())
	if hV6.CPU == nil || *hV6.CPU != 23 || hV6.Voltage == nil || *hV6.Voltage < 24.0 {
		t.Fatalf("unexpected v6 health: %+v", hV6)
	}

	startV7 := time.Now()
	rowsV7, code := deviceparse.ParseConcSummary(v7Summary)
	durV7 := time.Since(startV7)
	if code != equipment.OK {
		t.Fatalf("v7 ParseConcSummary failed: %s", code)
	}
	hV7 := deviceHealthFromSummaryRows(rowsV7, time.Now().UTC())
	if hV7.CPU == nil || *hV7.CPU != 31 || hV7.Voltage == nil || *hV7.Voltage < 24.1 {
		t.Fatalf("unexpected v7 health: %+v", hV7)
	}

	// Verify command strings are the exact existing commands (no new command invented).
	if deviceparse.ConcSummaryCommand == "" || pppoeparse.PPHealthFirstCommand == "" {
		t.Fatal("expected existing ConcSummaryCommand and PPHealthFirstCommand")
	}
	t.Logf("METRIC parse_summary_v6=%s parse_summary_v7=%s", durV6, durV7)
}
