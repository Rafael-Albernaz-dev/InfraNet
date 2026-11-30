package pulse

// Aceite L-COLETOR-1B (Claude, 30/11). Grill GRILL-COLETOR-EMPRESAS-PAUTA §1:
// "sem rede" é decidido pelo coletor. A borda parada deixa de congelar as
// quedas: vira evento real e o resto da rede segue medido (OFFLINE de verdade).
// Ninguém respondendo continua sendo "sem rede", sem queda para ninguém.

import (
	"testing"
	"time"
)

func rede1BAt(sec int) time.Time {
	return time.Date(2026, 11, 30, 14, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second)
}

func rede1BBordaCaiu() *Tracker {
	tr := NewTracker()
	borda := Target{ID: "borda", Address: "192.0.2.1", Edge: true}
	alvo := Target{ID: "alvo", Address: "192.0.2.20"}
	conc := Target{ID: "conc", Address: "192.0.2.2"}
	tr.Sync([]Target{borda, alvo, conc})
	for _, tg := range []Target{borda, alvo, conc} {
		tr.Record(tg, Reply, rede1BAt(0))
	}
	for i := 1; i <= 3; i++ {
		tr.Record(borda, NoReply, rede1BAt(i*10))
		tr.Record(alvo, NoReply, rede1BAt(i*10))
		tr.Record(conc, Reply, rede1BAt(i*10+1))
	}
	return tr
}

func TestColetor1BBordaParadaNaoCongelaARede(t *testing.T) {
	snap := rede1BBordaCaiu().Snapshot(rede1BAt(35))
	if snap.Network != NetworkOK {
		t.Fatalf("borda parada com o concentrador respondendo virou %q; esperado rede ok", snap.Network)
	}
}

func TestColetor1BBordaEOutrosCaemDeVerdade(t *testing.T) {
	snap := rede1BBordaCaiu().Snapshot(rede1BAt(35))
	if got := snap.Devices["borda"].State; got != Offline {
		t.Fatalf("borda parada ficou %q; esperado OFFLINE (evento real)", got)
	}
	if got := snap.Devices["alvo"].State; got != Offline {
		t.Fatalf("equipamento sem resposta com a borda parada ficou %q; esperado OFFLINE medido", got)
	}
	if got := snap.Devices["conc"].State; got != Online {
		t.Fatalf("concentrador respondendo ficou %q", got)
	}
}

func TestColetor1BNinguemRespondeSegueSemRede(t *testing.T) {
	tr := NewTracker()
	a := Target{ID: "a", Address: "192.0.2.10"}
	b := Target{ID: "b", Address: "192.0.2.11"}
	tr.Sync([]Target{a, b})
	tr.Record(a, Reply, rede1BAt(0))
	tr.Record(b, Reply, rede1BAt(0))
	for i := 1; i <= 3; i++ {
		tr.Record(a, NoReply, rede1BAt(i*10))
		tr.Record(b, NoReply, rede1BAt(i*10))
	}
	snap := tr.Snapshot(rede1BAt(35))
	if snap.Network != NoResponse || snap.Devices["a"].State != Unknown || len(snap.Bursts) != 0 {
		t.Fatalf("ninguém respondendo: rede %q, a %q, rajadas %d", snap.Network, snap.Devices["a"].State, len(snap.Bursts))
	}
}
