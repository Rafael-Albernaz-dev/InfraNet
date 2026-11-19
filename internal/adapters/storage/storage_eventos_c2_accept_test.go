package storage

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

// Aceite L-EVENTOS-A Correção 2 (Claude, 19/11). Não editar.
// Usa os helpers do aceite da L-EVENTOS-A (aceiteEvCount, aceiteEvSave, aceiteEvOnly).

func aceiteC2Exec(t *testing.T, j *journey, query string, args ...any) int64 {
	t.Helper()
	res, err := j.st.unit.Exec(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func aceiteC2Network(t *testing.T, j *journey, kind string, start, end time.Time) int64 {
	t.Helper()
	return aceiteC2Exec(t, j, "INSERT INTO network_events(kind,started_at,ended_at) VALUES(?,?,?)",
		kind, equipment.PPTime(start), equipment.PPTime(end))
}

// A migration 022 (só limpeza, pode rodar de novo) limpa o que a versão com bug
// gravou no banco real em 19/11: toda rajada (todas eram falsas) com as marcas
// nos OFFLINE, e evento de perda de rede com menos de 20 s, que a regra nova
// não consegue produzir. O evento real de 6 min fica.
func TestAceiteEvC2MigracaoLimpaRajadasFalsas(t *testing.T) {
	j, a := ppStoreSetup(t)
	at := time.Now().UTC().Add(-2 * time.Hour)
	burst := aceiteC2Exec(t, j,
		"INSERT INTO network_events(kind,started_at,devices,members_json) VALUES('BURST',?,3,'[]')",
		equipment.PPTime(at))
	aceiteC2Exec(t, j, "INSERT INTO device_pulse_events(device_id,kind,started_at,burst_id) VALUES(?,'OFFLINE',?,?)",
		a.Device.ID, equipment.PPTime(at.Add(-30*24*time.Hour)), burst)
	aceiteC2Network(t, j, "NO_NETWORK", at, at.Add(4*time.Second))
	aceiteC2Network(t, j, "NO_EDGE_ACCESS", at.Add(time.Minute), at.Add(7*time.Minute))
	aceiteC2Exec(t, j, "DELETE FROM schema_migrations WHERE version=22")
	if err := applyCompanyMigration(j.st.unit, 22, companySchemas()[21]); err != nil {
		t.Fatal(err)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM network_events WHERE kind='BURST'"); n != 0 {
		t.Fatalf("%d rajadas falsas ficaram", n)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM device_pulse_events WHERE burst_id IS NOT NULL"); n != 0 {
		t.Fatalf("%d OFFLINE ainda marcados com rajada falsa", n)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM device_pulse_events WHERE device_id=?", a.Device.ID); n != 1 {
		t.Fatal("a migration apagou a queda do equipamento; devia só tirar a marca")
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='NO_NETWORK'"); n != 0 {
		t.Fatal("evento de 4 s ficou")
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='NO_EDGE_ACCESS'"); n != 1 {
		t.Fatal("o evento real de 6 min sumiu")
	}
}

// O motivo do evento aberto fica gravado, e o mais específico (verificado) não
// é trocado de volta pelo motivo só observado.
func TestAceiteEvC2MotivoGravadoNoEvento(t *testing.T) {
	j, a := ppStoreSetup(t)
	at := time.Now().UTC().Add(-time.Hour)
	aceiteEvSave(t, j, aceiteEvOnly(a, pulse.NetworkOK, pulse.Online, at), at)
	reasons := []string{pulse.ReasonEdgeSilent, pulse.ReasonVPNDown, pulse.ReasonEdgeSilent}
	for i, reason := range reasons {
		lost := at.Add(time.Duration(i+1) * time.Minute)
		snap := aceiteEvOnly(a, pulse.EdgeUnreachable, pulse.Unknown, lost)
		snap.Reason = reason
		aceiteEvSave(t, j, snap, lost)
	}
	q := "SELECT COUNT(*) FROM events WHERE kind='NO_EDGE_ACCESS' AND ended_at='' AND reason=?"
	if n := aceiteEvCount(t, j, q, pulse.ReasonVPNDown); n != 1 {
		t.Fatalf("motivo do evento aberto: %d com %q, esperado 1", n, pulse.ReasonVPNDown)
	}
}
