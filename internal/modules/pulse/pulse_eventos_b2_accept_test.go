package pulse

import (
	"testing"
	"time"
)

// Aceite L-EVENTOS-B (parte da antiga B2; Claude, 19/11). Não editar.

// AP perdeu clientes: a mesma regra da queda do servidor PPPoE, ao menos metade e
// ao menos 5 clientes a menos que o maior número visto nos 2 min anteriores.
func TestAceiteAPPerdeuClientes(t *testing.T) {
	t0 := time.Date(2026, 11, 19, 13, 40, 0, 0, time.UTC)
	s := func(sec, n int) ClientSample {
		return ClientSample{At: t0.Add(time.Duration(sec) * time.Second), Clients: n}
	}
	cases := []struct {
		name     string
		previous []ClientSample
		current  ClientSample
		peak     int
		lost     bool
	}{
		{"18 para 4", []ClientSample{s(0, 18), s(60, 17)}, s(120, 4), 18, true},
		{"8 para 3", []ClientSample{s(60, 8)}, s(120, 3), 8, true},
		{"menos de 5", []ClientSample{s(60, 9)}, s(120, 5), 9, false},
		{"menos da metade", []ClientSample{s(60, 20)}, s(120, 11), 20, false},
		{"pico de mais de 2 min", []ClientSample{s(-60, 18), s(60, 4)}, s(120, 4), 4, false},
	}
	for _, c := range cases {
		peak, lost := ClientsLost(c.previous, c.current)
		if lost != c.lost || (c.lost && peak != c.peak) {
			t.Errorf("%s: pico %d perdeu %v, esperado %d %v", c.name, peak, lost, c.peak, c.lost)
		}
	}
}

// Número de série trocado é equipamento substituído; série vazia (equipamento sem
// routerboard ou leitura antiga) nunca gera evento.
func TestAceiteSerialTrocadoEhSubstituicao(t *testing.T) {
	before, after := Identity{Name: "AP-NORTE", Serial: "AAA111"}, Identity{Name: "AP-NORTE", Serial: "BBB222"}
	changes := IdentityChanges(before, after)
	if len(changes) != 1 || changes[0].Kind != "replaced" || changes[0].Before != "AAA111" || changes[0].After != "BBB222" {
		t.Fatalf("troca de série: %+v", changes)
	}
	if got := IdentityChanges(Identity{Serial: ""}, Identity{Serial: "BBB222"}); len(got) != 0 {
		t.Fatalf("série que passou a ser lida não é substituição: %+v", got)
	}
}
