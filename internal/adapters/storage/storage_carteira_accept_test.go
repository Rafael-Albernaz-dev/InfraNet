package storage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-CARTEIRA (Claude, 19/11). Não editar.
// O script do SGP apaga e recria os cadastros a cada 6 h; uma leitura no meio
// dele não pode virar "removido". Só conta a ausência em duas leituras completas
// com pelo menos 2 min entre elas, e o login continua na carteira até confirmar.

var aceiteCartT0 = time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)

func aceiteCartSave(
	t *testing.T, j *journey, target equipment.PPTarget, minutes float64, limited bool, logins ...string,
) {
	t.Helper()
	rows := []equipment.PPReadRow{}
	for i, login := range logins {
		rows = append(rows, equipment.PPReadRow{Kind: "secret", Entry: &equipment.PPPEntry{
			ID: fmt.Sprintf("*%d", i), Kind: "secret", Name: login, Profile: "SGP-PLANO-ID43", Client: "Cliente " + login,
			LastOut: "2026-11-18 21:14:00", LastReason: "peer is not responding", LastCaller: "02:00:5E:00:00:07",
		}})
	}
	at := aceiteCartT0.Add(time.Duration(minutes * float64(time.Minute)))
	result := &equipment.PPReadResult{
		Scope: equipment.PPPCatalogScope, Ended: equipment.PPTime(at), CatalogLimited: limited, Rows: rows,
	}
	revision := target.Credential.Metadata.Revision
	if c := j.st.SavePPPCatalog(context.Background(), companyX, target.Device, revision, result); c != equipment.OK {
		t.Fatal(c)
	}
}

func aceiteCartRemoved(t *testing.T, j *journey, target equipment.PPTarget) []equipment.PPPEntry {
	t.Helper()
	out, c := j.st.ReadPPPRemovals(context.Background(), companyX, target.Device.ID)
	if c != equipment.OK {
		t.Fatal(c)
	}
	return out
}

func aceiteCartWallet(t *testing.T, j *journey, target equipment.PPTarget) map[string]bool {
	t.Helper()
	w, c := j.st.ReadPPPWallet(context.Background(), companyX, target.Device.ID)
	if c != equipment.OK {
		t.Fatal(c)
	}
	return w
}

// Removido guarda a data da primeira leitura sem o cadastro e os últimos dados dele.
func aceiteCartRemovedCarla(t *testing.T, removed []equipment.PPPEntry, device string) {
	t.Helper()
	first := equipment.PPTime(aceiteCartT0.Add(time.Minute))
	if len(removed) != 1 {
		t.Fatalf("esperado 1 removido, veio %+v", removed)
	}
	r := removed[0]
	if r.Name != "carla" || r.State != "REMOVED" || r.At != first || r.DeviceID != device {
		t.Fatalf("removido esperado carla em %s; veio %+v", first, r)
	}
	if r.Client != "Cliente carla" || r.Profile != "SGP-PLANO-ID43" || r.LastOut == "" {
		t.Fatalf("removido sem os últimos dados do cadastro: %+v", r)
	}
}

func TestAceiteCarteiraRemocaoPedeDuasLeituras(t *testing.T) {
	j, target := ppStoreSetup(t)
	if w := aceiteCartWallet(t, j, target); w != nil {
		t.Fatalf("sem catálogo salvo a carteira é desconhecida (nil); veio %v", w)
	}
	aceiteCartSave(t, j, target, 0, false, "ana", "bia", "carla")
	aceiteCartSave(t, j, target, 1, false, "ana", "bia")
	aceiteCartSave(t, j, target, 2.5, false, "ana", "bia")
	if n := len(aceiteCartRemoved(t, j, target)); n != 0 {
		t.Fatalf("%d removidos com menos de 2 min de ausência", n)
	}
	if w := aceiteCartWallet(t, j, target); !w["carla"] || !w["ana"] || len(w) != 3 {
		t.Fatalf("carla ainda não confirmada deve continuar na carteira: %v", w)
	}
	aceiteCartSave(t, j, target, 4, false, "ana", "bia")
	aceiteCartRemovedCarla(t, aceiteCartRemoved(t, j, target), target.Device.ID)
	if w := aceiteCartWallet(t, j, target); w["carla"] || len(w) != 2 {
		t.Fatalf("carla removida não fica na carteira: %v", w)
	}
}

func TestAceiteCarteiraScriptDoSGPNaoRemove(t *testing.T) {
	j, target := ppStoreSetup(t)
	aceiteCartSave(t, j, target, 0, false, "ana", "bia")
	aceiteCartSave(t, j, target, 1, false, "ana")
	aceiteCartSave(t, j, target, 5, false, "ana", "bia")
	aceiteCartSave(t, j, target, 10, false, "ana", "bia")
	if n := len(aceiteCartRemoved(t, j, target)); n != 0 {
		t.Fatalf("login que voltou na leitura seguinte virou removido (%d)", n)
	}
}

func TestAceiteCarteiraLeituraIncompletaNaoRemove(t *testing.T) {
	j, target := ppStoreSetup(t)
	aceiteCartSave(t, j, target, 0, false, "ana", "bia")
	aceiteCartSave(t, j, target, 1, true, "ana")
	aceiteCartSave(t, j, target, 5, true, "ana")
	aceiteCartSave(t, j, target, 6, false)
	aceiteCartSave(t, j, target, 10, false)
	if n := len(aceiteCartRemoved(t, j, target)); n != 0 {
		t.Fatalf("leitura limitada ou sem nenhum cadastro removeu %d", n)
	}
	if w := aceiteCartWallet(t, j, target); !w["ana"] || !w["bia"] {
		t.Fatalf("carteira perdeu cadastros por leitura incompleta: %v", w)
	}
}

func TestAceiteCarteiraQuemVoltaSaiDosRemovidos(t *testing.T) {
	j, target := ppStoreSetup(t)
	aceiteCartSave(t, j, target, 0, false, "ana", "carla")
	aceiteCartSave(t, j, target, 1, false, "ana")
	aceiteCartSave(t, j, target, 4, false, "ana")
	if n := len(aceiteCartRemoved(t, j, target)); n != 1 {
		t.Fatalf("esperado 1 removido, veio %d", n)
	}
	aceiteCartSave(t, j, target, 60, false, "ana", "carla")
	if n := len(aceiteCartRemoved(t, j, target)); n != 0 {
		t.Fatalf("cliente reativado continua como removido (%d)", n)
	}
	if w := aceiteCartWallet(t, j, target); !w["carla"] {
		t.Fatalf("cliente reativado fora da carteira: %v", w)
	}
}
