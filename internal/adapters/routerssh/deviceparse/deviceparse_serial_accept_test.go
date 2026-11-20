package deviceparse

import (
	"strings"
	"testing"
)

// Aceite L-EVENTOS-B (parte da antiga B2; Claude, 19/11). Não editar. A leitura de
// 1 min passa a trazer o número de série, que falta em CHR/x86 sem routerboard.
func TestAceiteLeituraDeUmMinutoTrazSerial(t *testing.T) {
	for name, script := range map[string]string{"concentrador": LiveConcentratorScript, "AP": LiveAPScript} {
		if !strings.Contains(script, "serial-number") || !strings.Contains(script, "on-error") {
			t.Fatalf("%s: script sem série tolerante a erro", name)
		}
	}
	r, fault := ParseLiveReading("L\t1\t3h4m5s\t5\t18\tAP-NORTE\t6.49.10\tRB912UAG\tAAA111\n")
	if fault != "" || r.Serial != "AAA111" || r.Identity != "AP-NORTE" || r.Clients != 18 {
		t.Fatalf("leitura com série: %+v %q", r, fault)
	}
	r, fault = ParseLiveReading("L\t1\t3h4m5s\t5\t18\tAP-NORTE\t6.49.10\tRB912UAG\t\n")
	if fault != "" || r.Serial != "" {
		t.Fatalf("sem routerboard a série fica vazia sem falhar: %+v %q", r, fault)
	}
}
