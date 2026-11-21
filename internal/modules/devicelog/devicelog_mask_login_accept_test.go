package devicelog

import (
	"strings"
	"testing"
)

// Aceite L-LOG Correção 3 (Claude, 20/11). Não editar.
// 1-R: o login saiu em `script/info` colado a `&` (username=<login>&...).
// A 2.ª passada acha o login do catálogo com qualquer vizinho que não seja letra ou número.

var aceiteM3Logins = map[string]bool{"cliente-0042": true, "joao.silva@isp": true}

func TestAceiteMascaraLoginColadoEmURL(t *testing.T) {
	cases := []string{
		"fetch: username=cliente-0042&acao=teste",
		"sync ok?login=cliente-0042&x=1",
		"falhou para cliente-0042.",
		`erro "cliente-0042"`,
		"/cliente-0042/status",
		"user=joao.silva@isp&acao=teste",
		"cliente-0042|plano",
	}
	for _, msg := range cases {
		got := MaskLogins(msg, aceiteM3Logins)
		if strings.Contains(got, "cliente-0042") || strings.Contains(got, "joao.silva") {
			t.Errorf("login vazou: %q -> %q", msg, got)
		}
	}
	if got := MaskLogins("fetch: username=cliente-0042&acao=teste", aceiteM3Logins); !strings.Contains(got, "&acao=teste") {
		t.Errorf("o resto da mensagem tem de ficar: %q", got)
	}
}

func TestAceiteMascaraLoginPreservaOutroTexto(t *testing.T) {
	msg := "script error: a&b failed for host 192.0.2.10 on ether1"
	if got := MaskLogins(msg, aceiteM3Logins); got != msg {
		t.Errorf("texto sem login não pode mudar: %q -> %q", msg, got)
	}
}
