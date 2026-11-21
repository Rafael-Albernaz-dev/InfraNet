package devicelog

import (
	"strings"
	"testing"
)

// Aceite L-LOG Correção 1 (Claude, 20/11). Não editar.
// Formas reais do 1-R no .7: o RouterOS repete o comando entre parênteses, e o
// login aparece sem <…> como argumento posicional (netwatch do RADIUS, script do ERP).
var aceiteMaskCommandEcho = []struct{ msg, keep string }{
	{"ppp secret <cliente-0042> changed by netwatch:type: simple, host: 192.0.2.1/action:93 " +
		"(/ppp secret set cliente-0042 disabled=no)", "disabled=no"},
	{"ppp secret <cliente-0042> changed by netwatch:type: simple, host: 192.0.2.1/action:93 " +
		"(/ppp secret set cliente-0042 disabled=yes)", "changed by netwatch"},
	{"ppp secret <cliente-0042> removed by ERP (/ppp secret remove cliente-0042)", "/ppp secret remove"},
	{"ppp secret <cliente-0042> changed by ERP (/ppp secret disable cliente-0042)", "/ppp secret disable"},
	{"ppp secret <cliente-0042> changed by ERP (/ppp secret enable cliente-0042)", "/ppp secret enable"},
	{"ppp secret <cliente-0042> changed by ERP (/ppp secret set numbers=cliente-0042 profile=PLANO-ID3)", "profile=PLANO-ID3"},
	{"ppp active <cliente-0042> removed by ERP (/ppp active remove [find name=cliente-0042])", "removed by ERP"},
}

func TestAceiteMascaraLoginNoEcoDoComando(t *testing.T) {
	for _, c := range aceiteMaskCommandEcho {
		got := Mask(c.msg)
		if strings.Contains(got, "cliente-0042") {
			t.Errorf("login vazou: %s", got)
		}
		if !strings.Contains(got, c.keep) {
			t.Errorf("máscara tirou %q, que não é dado de cliente: %s", c.keep, got)
		}
	}
	// Número interno do RouterOS não é dado de cliente e fica.
	if keep := "ppp secret <•••> removed by ERP (/ppp secret remove *862F)"; Mask(keep) != keep {
		t.Fatalf("máscara mexeu no número interno: %s", Mask(keep))
	}
}
