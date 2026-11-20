package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

// Aceite L-EVENTOS-B (parte da antiga B2; Claude, 19/11). Não editar. Usa aceiteEvCount.
func TestAceiteSerialNovoViraEquipamentoSubstituido(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	read := func(at time.Time, serial string) {
		t.Helper()
		r := pulse.Reading{Identity: "CCR-1", Firmware: "7.14.3", Model: "RB4011", Serial: serial,
			At: at, Uptime: time.Hour + at.Sub(t0)}
		if c := j.st.SavePulseReading(context.Background(), companyX, target, r); c != equipment.OK {
			t.Fatal(c)
		}
	}
	read(t0, "")
	read(t0.Add(time.Minute), "AAA111")
	read(t0.Add(2*time.Minute), "AAA111")
	read(t0.Add(3*time.Minute), "BBB222")
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='REPLACED'"); n != 1 {
		t.Fatalf("%d eventos de substituição, esperado 1", n)
	}
	var before, after string
	err := j.st.unit.QueryRow("SELECT before_value,after_value FROM events WHERE kind='REPLACED'").Scan(&before, &after)
	if err != nil || before != "AAA111" || after != "BBB222" {
		t.Fatalf("substituição: %q → %q (%v)", before, after, err)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='REBOOT'"); n != 0 {
		t.Fatal("leituras seguidas sem reinício geraram REBOOT")
	}
}
