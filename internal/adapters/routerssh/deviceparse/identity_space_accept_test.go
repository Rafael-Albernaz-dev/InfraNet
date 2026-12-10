package deviceparse

import (
	"testing"

	"infradesktop/internal/modules/pulse"
)

// Aceite L-EVENTOS-AP (10/12/2026): um AP com espaço no fim do nome ficou 8 dias
// sem saúde nem log (1.163 leituras seguidas descartadas).
func TestAceiteIdentityTextNeverDropsTheReading(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"espaço no fim":      "L\t1\t1d2h3m4s\t7\t6\tAP-TESTE \t6.49.19 (long-term)\tRB912UAG\n",
		"espaço no firmware": "L\t1\t1d2h3m4s\t7\t6\tAP-TESTE\t6.49.19 (long-term) \tRB912UAG \n",
	} {
		reading, fault := ParseLiveReading(line)
		if fault != pulse.ReadOK {
			t.Fatalf("%s: reading dropped with fault=%v", name, fault)
		}
		if reading.Identity != "AP-TESTE" || reading.Firmware != "6.49.19 (long-term)" || reading.Model != "RB912UAG" {
			t.Fatalf("%s: text not trimmed: %q %q %q", name, reading.Identity, reading.Firmware, reading.Model)
		}
	}
	reading, fault := ParseLiveReading("L\t1\t1d2h3m4s\t7\t6\tAP\x01RUIM\t6.49.19\tRB912UAG\n")
	if fault != pulse.ReadOK || reading.Identity != "" || reading.Uptime == 0 {
		t.Fatalf("invalid name must only blank the name: fault=%v identity=%q", fault, reading.Identity)
	}
}
