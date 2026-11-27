package inventory

import (
	"strings"
	"testing"
	"time"
)

// Aceite L-WORKSPACE-A (Claude, 27/11). Não editar. Copiar para internal/modules/inventory/.
// Observação, Manutenção e Lixeira do menu do botão direito (TELAS rev. 10 + rev. 12.3).
// Funções puras sobre Device/State; a persistência (migration 030) e o IPC são do executor.

var aceiteWsT0 = time.Date(2026, 11, 27, 14, 0, 0, 0, time.UTC)

func aceiteWsState() *State {
	return &State{Devices: []Device{
		{ID: "eq-1", Name: "AP-0001", Active: true, Revision: 4},
		{ID: "eq-2", Name: "CPE-0001", Active: true, Revision: 2},
	}}
}

func TestAceiteObservacaoGuardaSemEspacosESobeRevisao(t *testing.T) {
	st := aceiteWsState()
	if c := SetDeviceNote(st, "eq-1", 4, "  troca de rádio em dezembro \n"); c != OK {
		t.Fatalf("observação válida: %v", c)
	}
	d := DeviceByID(st, "eq-1")
	if d.Note != "troca de rádio em dezembro" || d.Revision != 5 {
		t.Fatalf("observação %q revisão %d", d.Note, d.Revision)
	}
	if c := SetDeviceNote(st, "eq-1", 5, ""); c != OK || DeviceByID(st, "eq-1").Note != "" {
		t.Fatal("observação vazia apaga")
	}
}

func TestAceiteObservacaoLimiteERevisaoVelha(t *testing.T) {
	st := aceiteWsState()
	if c := SetDeviceNote(st, "eq-1", 4, strings.Repeat("á", 501)); c != Invalid {
		t.Fatalf("acima de 500 caracteres = Invalid, veio %v", c)
	}
	if c := SetDeviceNote(st, "eq-1", 3, "x"); c != Revision {
		t.Fatalf("revisão velha = Revision, veio %v", c)
	}
}

func TestAceiteManutencaoValeAteOPrazoEDepoisSomeSozinha(t *testing.T) {
	st := aceiteWsState()
	ate := aceiteWsT0.Add(time.Hour)
	if c := StartMaintenance(st, "eq-1", 4, ate, "troca de rádio", aceiteWsT0); c != OK {
		t.Fatalf("manutenção válida: %v", c)
	}
	d := *DeviceByID(st, "eq-1")
	if !InMaintenance(d, aceiteWsT0.Add(59*time.Minute)) {
		t.Fatal("dentro do prazo está em manutenção")
	}
	if InMaintenance(d, ate) || InMaintenance(d, ate.Add(time.Minute)) {
		t.Fatal("no prazo ou depois, a manutenção acabou sem ação do usuário")
	}
	if !CollectionActive(d) {
		t.Fatal("em manutenção a coleta continua")
	}
}

func TestAceiteManutencaoRecusaPrazoInvalidoEEncerra(t *testing.T) {
	st := aceiteWsState()
	if c := StartMaintenance(st, "eq-1", 4, aceiteWsT0, "x", aceiteWsT0); c != Invalid {
		t.Fatalf("prazo no passado/agora = Invalid, veio %v", c)
	}
	if c := StartMaintenance(st, "eq-1", 4, aceiteWsT0.Add(31*24*time.Hour), "x", aceiteWsT0); c != Invalid {
		t.Fatalf("prazo acima de 30 dias = Invalid, veio %v", c)
	}
	if c := StartMaintenance(st, "eq-1", 4, aceiteWsT0.Add(2*time.Hour), "", aceiteWsT0); c != OK {
		t.Fatalf("motivo é opcional: %v", c)
	}
	if c := EndMaintenance(st, "eq-1", 5); c != OK || InMaintenance(*DeviceByID(st, "eq-1"), aceiteWsT0) {
		t.Fatal("Encerrar manutenção termina na hora")
	}
}

func TestAceiteLixeiraParaColetaERestauraComHistorico(t *testing.T) {
	st := aceiteWsState()
	if c := TrashDevice(st, "eq-2", 2, aceiteWsT0); c != OK {
		t.Fatalf("excluir: %v", c)
	}
	d := DeviceByID(st, "eq-2")
	if d == nil || d.TrashedAt == "" || CollectionActive(*d) {
		t.Fatal("na Lixeira: continua no estado (com histórico), marcado e sem coleta")
	}
	if c := RestoreDevice(st, "eq-2", d.Revision); c != OK {
		t.Fatalf("restaurar: %v", c)
	}
	d = DeviceByID(st, "eq-2")
	if d.TrashedAt != "" || !CollectionActive(*d) {
		t.Fatal("restaurado volta à coleta")
	}
}

func TestAceiteLixeiraApagaDeVezSoDepoisDe30Dias(t *testing.T) {
	st := aceiteWsState()
	if c := TrashDevice(st, "eq-2", 2, aceiteWsT0); c != OK {
		t.Fatalf("excluir: %v", c)
	}
	if ids := PurgeTrash(st, aceiteWsT0.Add(29*24*time.Hour)); len(ids) != 0 || DeviceByID(st, "eq-2") == nil {
		t.Fatal("antes de 30 dias nada é apagado")
	}
	ids := PurgeTrash(st, aceiteWsT0.Add(30*24*time.Hour))
	if len(ids) != 1 || ids[0] != "eq-2" || DeviceByID(st, "eq-2") != nil || DeviceByID(st, "eq-1") == nil {
		t.Fatalf("aos 30 dias apaga só o da Lixeira: %v", ids)
	}
}

func TestAceiteInativoNaoColeta(t *testing.T) {
	if CollectionActive(Device{ID: "eq-3", Active: false}) {
		t.Fatal("inativo não coleta (regra já existente, agora pelo mesmo predicado)")
	}
}
