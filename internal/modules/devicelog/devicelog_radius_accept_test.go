package devicelog

import "testing"

// Aceite L-LOG Correção 1 (Claude, 20/11). Não editar.
// Forma real do .7: o netwatch liga (disabled=no) e desliga (disabled=yes) os
// secrets locais quando o RADIUS cai e volta. Vira contingência, não mudança de configuração.
func TestAceiteContingenciaDoRadius(t *testing.T) {
	const on = "ppp secret <cliente-0042> changed by netwatch:type: simple, host: 192.0.2.1/action:93 " +
		"(/ppp secret set cliente-0042 disabled=no)"
	const off = "ppp secret <cliente-0042> changed by netwatch:type: simple, host: 192.0.2.1/action:94 " +
		"(/ppp secret set cliente-0042 disabled=yes)"
	for _, msg := range []string{on, off} {
		got := Classify("system,info", msg)
		if got.Event != "RADIUS_FALLBACK" || got.Subject != "192.0.2.1" || got.Category != CatConfig {
			t.Errorf("%q: %+v, esperado RADIUS_FALLBACK/192.0.2.1/config", msg, got)
		}
	}
	if got := Classify("system,info", on); got.Severity != SevWarning {
		t.Errorf("contingência ligada deve ser aviso: %+v", got)
	}
	// O mesmo comando dado por uma pessoa ou pelo ERP continua mudança de configuração.
	human := "ppp secret <cliente-0042> changed by tecnico (/ppp secret set cliente-0042 disabled=no)"
	if got := Classify("system,info", human); got.Event != EventConfigChange {
		t.Errorf("mudança humana virou %+v", got)
	}
}
