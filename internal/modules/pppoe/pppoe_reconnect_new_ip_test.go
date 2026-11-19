package pppoe

import (
	"testing"
	"time"
)

// Homologação de 19/11: o cliente reconectou com IP novo e a sessão antiga ficou
// ainda algumas leituras ao lado da nova. Depois, a antiga não pode virar uma
// linha OFFLINE do mesmo login, nem com o login na carteira.
func TestReconnectWithNewIPNeverKeepsOldSessionOffline(t *testing.T) {
	at := time.Date(2026, 11, 19, 14, 0, 0, 0, time.UTC)
	oldRow := PPRow{ID: "old", RemoteID: "*a1", SessionID: "s1", Login: "ana", Address: "100.64.1.40",
		Uptime: PPInterval{Min: 600, Max: 601, Known: true}}
	newRow := PPRow{ID: "new", RemoteID: "*a2", SessionID: "s2", Login: "ana", Address: "100.64.1.18",
		Uptime: PPInterval{Min: 5, Max: 6, Known: true}}
	a := makeOfflineTestObservation("a", at, oldRow)
	b := makeOfflineTestObservation("b", at.Add(time.Minute), oldRow, newRow)
	c := makeOfflineTestObservation("c", at.Add(2*time.Minute), newRow)
	c.Wallet = map[string]bool{"ana": true}
	for _, step := range [][2]*PPObservation{{nil, a}, {a, b}, {b, c}} {
		if code := ReconcilePP(step[0], step[1]); code != OK {
			t.Fatal(code)
		}
	}
	if c.Offline != 0 || len(c.Rows) != 1 || c.Rows[0].Address != newRow.Address {
		t.Fatalf("sessão antiga ficou ao lado da nova: offline=%d rows=%+v", c.Offline, c.Rows)
	}
	// Banco com a linha duplicada já gravada se corrige na leitura seguinte.
	stale := makeOfflineTestObservation("stale", at.Add(3*time.Minute), newRow)
	old := oldRow
	old.State, old.AbsentEnd = "OFFLINE", PPTime(at.Add(time.Minute))
	stale.Rows = append(stale.Rows, old)
	d := makeOfflineTestObservation("d", at.Add(4*time.Minute), newRow)
	d.Wallet = map[string]bool{"ana": true}
	if code := ReconcilePP(stale, d); code != OK || d.Offline != 0 || len(d.Rows) != 1 {
		t.Fatalf("linha OFFLINE duplicada não saiu: %v offline=%d rows=%d", code, d.Offline, len(d.Rows))
	}
}
