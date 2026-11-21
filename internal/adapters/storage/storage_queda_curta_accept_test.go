package storage

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-LOG Correção 3 (Claude, 20/11). Não editar. Usa helpers dos aceites da L-EVENTOS-B.
// 1-R, .7: a sessão nasceu às 18:03:33 e caiu às 18:03:38, entre duas amostras.
// O coletor nunca a viu, mas o log tem a queda: ela entra no Histórico, uma vez só,
// sem tirar a queda anterior já conciliada.

func TestAceiteQuedaCurtaSoNoLogEntraNoHistorico(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	insert := func(key string, from, to time.Time) {
		ended := ""
		if !to.IsZero() {
			ended = equipment.PPTime(to)
		}
		_, err := j.st.unit.Exec("INSERT INTO session_history(device_id,login,session_key,kind,connected_at,"+
			"disconnected_at,reason,row_json) VALUES(?,'ana',?,'session',?,?,'','{}')",
			target.Device.ID, key, equipment.PPTime(from), ended)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("k1", t0.Add(-time.Hour), t0.Add(-30*time.Second))
	insert("k2", t0.Add(40*time.Second), time.Time{})
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", t0.Add(-30*time.Second)), aceiteLogDrop("ana", t0.Add(5*time.Second)))
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", t0.Add(5*time.Second)))
	q := "SELECT COUNT(*) FROM session_history WHERE login='ana' AND kind='session' AND disconnected_at=? AND reason=?"
	if n := aceiteEvCount(t, j, q, equipment.PPTime(t0.Add(-30*time.Second)), "A CPE parou de responder"); n != 1 {
		t.Fatalf("a queda já conciliada mudou: %d", n)
	}
	if n := aceiteEvCount(t, j, q, equipment.PPTime(t0.Add(5*time.Second)), "A CPE parou de responder"); n != 1 {
		t.Fatalf("a queda curta vista só no log tem de entrar 1 vez no histórico: %d", n)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM session_history WHERE login='ana' AND kind='session'"); n != 3 {
		t.Fatalf("esperado k1, a sessão curta e k2: %d linhas", n)
	}
}
