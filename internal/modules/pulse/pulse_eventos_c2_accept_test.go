package pulse

import (
	"testing"
	"time"
)

// Aceite L-EVENTOS-A Correção 2 (Claude, 19/11). Não editar.
// Usa os helpers do aceite da L-EVENTOS-A (aceiteEvAt, aceiteEvTargets, aceiteEvState).

func aceiteC2Fresh(targets []Target) (*Tracker, map[string]Target) {
	tr := NewTracker()
	tr.Sync(targets)
	byID := map[string]Target{}
	for _, target := range targets {
		byID[target.ID] = target
	}
	return tr, byID
}

func aceiteC2NoBurst(t *testing.T, snap Snapshot, when string) {
	t.Helper()
	if len(snap.Bursts) != 0 {
		t.Fatalf("%s: rajada %v", when, snap.Bursts)
	}
}

// Quem já estava caído quando o serviço subiu (nunca respondeu nesta execução,
// mesmo com última resposta antiga restaurada do banco) fica OFFLINE, mas não
// forma rajada: a queda dele não foi vista agora.
func TestAceiteEvC2JaCaidosNaoFormamRajada(t *testing.T) {
	tr, ts := aceiteC2Fresh(aceiteEvTargets(true, "a", "b", "c", "f"))
	old := aceiteEvAt(0).Add(-30 * 24 * time.Hour)
	tr.Restore(map[string]DeviceStatus{
		"a": {Address: ts["a"].Address, LastReply: old},
		"b": {Address: ts["b"].Address, LastReply: old},
	})
	for s := 5; s <= 120; s += 5 {
		tr.Record(ts["borda"], Reply, aceiteEvAt(s))
		tr.Record(ts["f"], Reply, aceiteEvAt(s))
		if s%10 == 0 {
			for _, id := range []string{"a", "b", "c"} {
				tr.Record(ts[id], NoReply, aceiteEvAt(s))
			}
		}
		aceiteC2NoBurst(t, tr.Snapshot(aceiteEvAt(s)), "segundo "+time.Duration(s*int(time.Second)).String())
	}
	snap := tr.Snapshot(aceiteEvAt(121))
	for _, id := range []string{"a", "b", "c"} {
		aceiteEvState(t, snap, id, Offline)
	}
}

// Na volta da borda, quem ainda falha uma vez enquanto a rota se refaz não vira
// OFFLINE nem abre rajada: precisa de 3 falhas novas depois da volta.
func TestAceiteEvC2VoltaDaBordaNaoAbreRajada(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(true, "a", "b", "c", "f"))
	for s := 10; s <= 60; s += 10 {
		for _, id := range []string{"borda", "a", "b", "c"} {
			tr.Record(ts[id], NoReply, aceiteEvAt(s))
		}
		tr.Record(ts["f"], Reply, aceiteEvAt(s))
	}
	if got := tr.Snapshot(aceiteEvAt(61)).Network; got != EdgeUnreachable {
		t.Fatalf("rede %q durante o corte, esperado %q", got, EdgeUnreachable)
	}
	tr.Record(ts["borda"], Reply, aceiteEvAt(70))
	tr.Record(ts["f"], Reply, aceiteEvAt(70))
	for _, id := range []string{"a", "b", "c"} {
		tr.Record(ts[id], NoReply, aceiteEvAt(72))
	}
	snap := tr.Snapshot(aceiteEvAt(73))
	aceiteC2NoBurst(t, snap, "uma falha depois da volta")
	for _, id := range []string{"a", "b", "c"} {
		if snap.Devices[id].State == Offline {
			t.Fatalf("%s OFFLINE com 1 falha depois da volta da borda", id)
		}
	}
	for _, id := range []string{"a", "b", "c"} {
		tr.Record(ts[id], Reply, aceiteEvAt(80))
	}
	aceiteC2NoBurst(t, tr.Snapshot(aceiteEvAt(81)), "depois de todos voltarem")
}

// Logo depois de o serviço subir, os primeiros alvos testados podem ser só os
// mortos. Sem uma volta completa (todo alvo testado ao menos uma vez), não há
// veredito de rede.
func TestAceiteEvC2SemVereditoAntesDeUmaVolta(t *testing.T) {
	tr, ts := aceiteC2Fresh(aceiteEvTargets(false, "a", "b", "c", "d"))
	tr.Record(ts["a"], NoReply, aceiteEvAt(1))
	tr.Record(ts["b"], NoReply, aceiteEvAt(2))
	if got := tr.Snapshot(aceiteEvAt(3)).Network; got != NetworkOK {
		t.Fatalf("rede %q com 2 de 4 alvos testados, esperado %q", got, NetworkOK)
	}
	tr.Record(ts["c"], NoReply, aceiteEvAt(4))
	tr.Record(ts["d"], NoReply, aceiteEvAt(5))
	if got := tr.Snapshot(aceiteEvAt(6)).Network; got != NoResponse {
		t.Fatalf("rede %q com os 4 testados e mudos, esperado %q", got, NoResponse)
	}
}
