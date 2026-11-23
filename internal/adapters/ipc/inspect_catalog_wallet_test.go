package ipc

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"testing"
	"time"
)

func TestInspectCatalogReadReportsPoolsWalletBlockedSecretsAndRemoved(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	poolsAvail := true
	catalogResult := func(at time.Time, includeEva bool) *equipment.PPReadResult {
		rows := []equipment.PPReadRow{
			{Kind: "pool", Entry: &equipment.PPPEntry{ID: "*p1", Kind: "pool", Name: "bloqueados", Ranges: "10.24.0.0/22"}},
			{Kind: "pool", Entry: &equipment.PPPEntry{ID: "*p2", Kind: "pool", Name: "cgnat", Ranges: "100.66.4.0/24"}},
			{Kind: "secret", Entry: &equipment.PPPEntry{ID: "*s1", Kind: "secret", Name: "ana", Profile: "SGP-BLOQUEADOS"}},
			{Kind: "secret", Entry: &equipment.PPPEntry{ID: "*s2", Kind: "secret", Name: "bia", Profile: "SGP-PLANO-100M"}},
		}
		if includeEva {
			rows = append(rows, equipment.PPReadRow{
				Kind: "secret", Entry: &equipment.PPPEntry{ID: "*s3", Kind: "secret", Name: "eva", Profile: "SGP-PLANO-50M"},
			})
		}
		return &equipment.PPReadResult{
			Scope: equipment.PPPCatalogScope, Started: equipment.PPTime(at), Ended: equipment.PPTime(at.Add(time.Second)),
			Rows: rows, PoolTotal: 2, PoolsAvailable: &poolsAvail,
			PayloadBytes: 512, MaxRowBytes: 128, MetadataBytes: 128,
		}
	}
	reads := []*equipment.PPReadResult{
		catalogResult(t0, true),
		catalogResult(t0.Add(time.Minute), false),
		catalogResult(t0.Add(5*time.Minute), false),
	}
	idx := 0
	fx.remote.readPP = func(_ context.Context, _ equipment.PPReadRequest) (*equipment.PPReadResult, equipment.Code) {
		res := reads[idx]
		idx++
		return res, equipment.OK
	}
	var report *InspectReadReport
	var code foundation.Code
	for range reads {
		report, code = fx.inspector.Read(ctx, "Concentrador-Teste", "ppp-catalog", false)
		if code != foundation.OK || report.Code != string(foundation.OK) {
			t.Fatalf("read failed: code=%s report=%+v", code, report)
		}
	}
	for k, want := range map[string]int{"pools": 2, "wallet": 2, "blocked_secrets": 1, "removed": 1} {
		if report.Counts[k] != want {
			t.Errorf("counts[%q] = %d, want %d (all=%+v)", k, report.Counts[k], want, report.Counts)
		}
	}
}
