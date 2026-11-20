package inventory

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-EVENTOS-B, item 0 (Claude, 19/11). Não editar. A presença da CPE vem
// da sessão PPP; ela só vale enquanto a lista do concentrador está nova (2 min,
// a mesma regra da lista PPP). Fora disso a CPE fica Sem estado, com a última hora vista.
func TestAceiteCPEComListaVelhaFicaSemEstado(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	cpe := func(readAt time.Time) Device {
		return Device{Active: true, CPELogin: &equipment.CPELogin{Login: "ana", Session: &equipment.CPESessionPresence{
			State: "ONLINE", Since: equipment.PPTime(now.Add(-time.Hour)), ReadAt: equipment.PPTime(readAt),
			LastOnline: equipment.PPTime(readAt)}}}
	}
	fresh := loginSessionPulse(cpe(now.Add(-time.Minute)), now)
	if fresh.State != "ONLINE" {
		t.Fatalf("lista de 1 min: %q, esperado ONLINE", fresh.State)
	}
	stale := loginSessionPulse(cpe(now.Add(-3*time.Minute)), now)
	if stale.State != "" || stale.LastReply != equipment.PPTime(now.Add(-3*time.Minute)) {
		t.Fatalf("lista de 3 min: estado %q, última %q; esperado Sem estado com a última leitura",
			stale.State, stale.LastReply)
	}
}
