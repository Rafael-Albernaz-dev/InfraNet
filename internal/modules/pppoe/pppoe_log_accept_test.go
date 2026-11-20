package pppoe

import "testing"

// Aceite L-EVENTOS-B (Claude, 19/11). Não editar. Mensagens reais do .7 e do .31
// (golden de 19/11), com o login trocado.

func TestAceiteLogMotivoDaQuedaPPPoE(t *testing.T) {
	cases := []struct{ msg, login, reason string }{
		{"<pppoe-cliente-0001>: terminating... - peer is not responding", "cliente-0001", "A CPE parou de responder"},
		{"<pppoe-cliente-0002>: terminating... - disconnected ", "cliente-0002", "A CPE encerrou a conexão"},
		{"<pppoe-cliente-0003>: terminating...", "cliente-0003", "Derrubada pelo concentrador"},
		{"<pppoe-cliente-0004>: terminating... - session closed", "cliente-0004", "Motivo do roteador: session closed"},
	}
	for _, c := range cases {
		login, reason, ok := LogDisconnect(c.msg)
		if !ok || login != c.login || reason != c.reason {
			t.Errorf("%q: %q %q %v, esperado %q %q", c.msg, login, reason, ok, c.login, c.reason)
		}
	}
	for _, msg := range []string{"SGP-L2TP: terminating... - session closed", "<pppoe-cliente-0001>: disconnected",
		"<pppoe-cliente-0001>: authenticated", "PPPoE connection established from 02:00:5E:00:00:01"} {
		if _, _, ok := LogDisconnect(msg); ok {
			t.Errorf("%q não é queda de cliente PPPoE", msg)
		}
	}
}

func TestAceiteLogLinkDePorta(t *testing.T) {
	cases := []struct {
		msg, iface, speed string
		up                bool
	}{
		{"ether7 link down", "ether7", "", false},
		{"ether2-painel link up (speed 100M, full duplex) ", "ether2-painel", "100M full", true},
		{"sfp-sfpplus1 link up (speed 10G, full duplex)", "sfp-sfpplus1", "10G full", true},
	}
	for _, c := range cases {
		iface, up, speed, ok := LogPortLink(c.msg)
		if !ok || iface != c.iface || up != c.up || speed != c.speed {
			t.Errorf("%q: %q %v %q %v", c.msg, iface, up, speed, ok)
		}
	}
	if _, _, _, ok := LogPortLink("ether1 excessive or late collision, link duplex mismatch?"); ok {
		t.Error("aviso de colisão não é queda de link")
	}
}
