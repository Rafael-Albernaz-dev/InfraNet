package pulse

import (
	"sort"
	"strconv"
	"testing"
	"time"
)

// Aceite L-EVENTOS-A, com a regra de borda atualizada pelo contrato 12.5.

var aceiteEvBase = time.Date(2026, 11, 19, 14, 0, 0, 0, time.UTC)

func aceiteEvAt(seconds int) time.Time { return aceiteEvBase.Add(time.Duration(seconds) * time.Second) }

func aceiteEvTargets(edge bool, ids ...string) []Target {
	out := []Target{}
	if edge {
		out = append(out, Target{ID: "borda", Address: "192.0.2.1", Edge: true})
	}
	for i, id := range ids {
		out = append(out, Target{ID: id, Address: "192.0.2." + strconv.Itoa(10+i), Edge: false})
	}
	return out
}

func aceiteEvTracker(targets []Target) (*Tracker, map[string]Target) {
	tr := NewTracker()
	tr.Sync(targets)
	byID := map[string]Target{}
	for _, target := range targets {
		byID[target.ID] = target
		tr.Record(target, Reply, aceiteEvAt(0))
	}
	return tr, byID
}

func aceiteEvState(t *testing.T, snap Snapshot, id string, want State) {
	t.Helper()
	if got := snap.Devices[id].State; got != want {
		t.Fatalf("%s: estado %q, esperado %q", id, got, want)
	}
}

func TestAceiteEventosBordaParadaGeraOffline(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(true, "a", "b", "c"))
	for i := 1; i <= 3; i++ {
		at := aceiteEvAt(10 * i)
		tr.Record(ts["borda"], NoReply, at)
		tr.Record(ts["a"], NoReply, at)
		tr.Record(ts["b"], NoReply, at)
		tr.Record(ts["c"], Reply, at)
	}
	snap := tr.Snapshot(aceiteEvAt(35))
	if snap.Network != NetworkOK {
		t.Fatalf("rede %q, esperado %q", snap.Network, NetworkOK)
	}
	aceiteEvState(t, snap, "a", Offline)
	aceiteEvState(t, snap, "b", Offline)
	aceiteEvState(t, snap, "borda", Offline)
	aceiteEvState(t, snap, "c", Online)
	if len(snap.Bursts) != 1 || len(snap.Bursts[0].Members) != 3 {
		t.Fatal("três quedas reais devem formar rajada", snap.Bursts)
	}
}

func TestAceiteEventosOfflineUsaQualquerAlvoRespondendo(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(true, "a", "c"))
	tr.Record(ts["borda"], NoReply, aceiteEvAt(10))
	for _, s := range []int{10, 11, 12} {
		tr.Record(ts["a"], NoReply, aceiteEvAt(s))
	}
	tr.Record(ts["c"], Reply, aceiteEvAt(12))
	aceiteEvState(t, tr.Snapshot(aceiteEvAt(13)), "a", Offline)
	tr.Record(ts["borda"], Reply, aceiteEvAt(14))
	aceiteEvState(t, tr.Snapshot(aceiteEvAt(15)), "a", Offline)
}

func TestAceiteEventosSemBordaMantemRegraAntiga(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(false, "a", "b"))
	for _, s := range []int{10, 20, 30} {
		tr.Record(ts["a"], NoReply, aceiteEvAt(s))
	}
	tr.Record(ts["b"], Reply, aceiteEvAt(30))
	snap := tr.Snapshot(aceiteEvAt(31))
	if snap.Network != NetworkOK {
		t.Fatalf("rede %q", snap.Network)
	}
	aceiteEvState(t, snap, "a", Offline)
}

// aceiteEvRun keeps the edge and "f" replying every 5 s; each id in starts fails
// every 10 s from its start second on.
func aceiteEvRun(tr *Tracker, ts map[string]Target, starts map[string]int, until int) {
	for s := 5; s <= until; s += 5 {
		tr.Record(ts["borda"], Reply, aceiteEvAt(s))
		tr.Record(ts["f"], Reply, aceiteEvAt(s))
		for id, start := range starts {
			if s >= start && (s-start)%10 == 0 {
				tr.Record(ts[id], NoReply, aceiteEvAt(s))
			}
		}
	}
}

func TestAceiteEventosRajadaComBordaRespondendo(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(true, "a", "b", "c", "d", "f"))
	aceiteEvRun(tr, ts, map[string]int{"a": 10, "b": 40, "c": 100, "d": 200}, 240)
	snap := tr.Snapshot(aceiteEvAt(241))
	if snap.Network != NetworkOK {
		t.Fatalf("rede %q", snap.Network)
	}
	for _, id := range []string{"a", "b", "c", "d"} {
		aceiteEvState(t, snap, id, Offline)
	}
	if len(snap.Bursts) != 1 {
		t.Fatalf("rajadas %v, esperado 1", snap.Bursts)
	}
	members := append([]string(nil), snap.Bursts[0].Members...)
	sort.Strings(members)
	if len(members) != 3 || members[0] != "a" || members[1] != "b" || members[2] != "c" {
		t.Fatalf("membros %v, esperado [a b c]: d caiu mais de 2 min depois", members)
	}
	if !snap.Bursts[0].Start.Equal(aceiteEvAt(10)) {
		t.Fatalf("início %v, esperado a primeira falha do primeiro membro", snap.Bursts[0].Start)
	}
}

func TestAceiteEventosDoisNaoFormamRajada(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(true, "a", "b", "f"))
	aceiteEvRun(tr, ts, map[string]int{"a": 10, "b": 20}, 60)
	snap := tr.Snapshot(aceiteEvAt(61))
	aceiteEvState(t, snap, "a", Offline)
	aceiteEvState(t, snap, "b", Offline)
	if len(snap.Bursts) != 0 {
		t.Fatal("2 equipamentos não formam rajada", snap.Bursts)
	}
}
