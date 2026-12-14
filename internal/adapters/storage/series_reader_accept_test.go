package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

// Aceite L-COLETOR-3A (Claude, 13/12/2026). O gráfico lê fora da trava do escritor
// (docs/decisions/PROPOSTA-L-COLETOR-3.md §1). lockCompanyWriter é a trava que TODO
// gravador da empresa usa (ronda, PPPoE, presença, GC). Vermelho até a série deixar de esperá-la.

func aceite3ASeries(ctx context.Context, j *journey, deviceID string) (monitoring.SeriesResult, equipment.Code) {
	return j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: deviceID, Kind: monitoring.KindCPU, Window: monitoring.Window1h,
	})
}

// Com um gravador segurando a trava da empresa, o gráfico responde em até 500 ms
// e enxerga o que já estava gravado antes.
func TestAceiteColetor3ASeriesReadsWhileWriterHoldsCompany(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	at := time.Now().UTC().Add(-2 * time.Minute)
	if _, err := j.st.unit.Exec(`INSERT INTO monitoring_device_buckets(device_id,resolution,bucket,
		cpu_min_x10,cpu_sum_x10,cpu_max_x10,cpu_n) VALUES(?,60,?,420,420,420,1)`,
		target.Device.ID, bucketFloor(at, 60)); err != nil {
		t.Fatal(err)
	}
	_, release := j.st.lockCompanyWriter(context.Background(), companyX)
	defer release()
	done := make(chan aceite3AResult, 1)
	go func() {
		res, code := aceite3ASeries(context.Background(), j, target.Device.ID)
		done <- aceite3AResult{res, code}
	}()
	select {
	case got := <-done:
		if got.code != equipment.OK || !aceite3AHasCPU(got.res, 42.0) {
			t.Fatalf("series must see committed bucket: code=%s points=%+v", got.code, got.res.Points)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("series blocked by writer for more than 500 ms")
	}
}

type aceite3AResult struct {
	res  monitoring.SeriesResult
	code equipment.Code
}

func aceite3AHasCPU(res monitoring.SeriesResult, want float64) bool {
	for _, p := range res.Points {
		if p.Max != nil && *p.Max == want {
			return true
		}
	}
	return false
}
