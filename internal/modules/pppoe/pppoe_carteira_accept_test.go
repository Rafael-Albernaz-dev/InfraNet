package pppoe

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-CARTEIRA (Claude, 19/11). Não editar.

func aceiteCartRow(login, address string) PPRow {
	return PPRow{ID: "r-" + login, RemoteID: "*" + login, SessionID: "s-" + login, Login: login,
		Address: address, Caller: "02:00:5E:00:00:07", Uptime: PPInterval{Min: 60, Max: 61, Known: true}}
}

func aceiteCartOffline(t *testing.T, o *PPObservation) map[string]PPRow {
	t.Helper()
	out := map[string]PPRow{}
	for _, r := range o.Rows {
		if r.State == "OFFLINE" {
			out[r.Login] = r
		}
	}
	return out
}

// OFFLINE fica enquanto o login tem cadastro no concentrador (a carteira), sem
// prazo. Sem cadastro (só RADIUS) ou com carteira desconhecida, vale a regra das 24 h.
func TestAceiteCarteiraOfflineFicaEnquantoTemCadastro(t *testing.T) {
	at := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	a := makeOfflineTestObservation("a", at, aceiteCartRow("ana", "198.51.100.7"), aceiteCartRow("bia", "198.51.100.8"))
	if c := ReconcilePP(nil, a); c != OK {
		t.Fatal(c)
	}
	b := makeOfflineTestObservation("b", at.Add(time.Minute))
	b.Wallet = map[string]bool{"ana": true}
	if c := ReconcilePP(a, b); c != OK || len(aceiteCartOffline(t, b)) != 2 {
		t.Fatalf("antes de 24 h os dois ficam OFFLINE: %v %v", c, b.Rows)
	}
	later := makeOfflineTestObservation("c", at.Add(30*24*time.Hour))
	later.Wallet = map[string]bool{"ana": true}
	if c := ReconcilePP(b, later); c != OK {
		t.Fatal(c)
	}
	off := aceiteCartOffline(t, later)
	if len(off) != 1 || off["ana"].AbsentEnd != b.Provenance.Ended {
		t.Fatalf("30 dias depois: só ana (com cadastro) fica, com a ausência original; veio %v", later.Rows)
	}
	unknown := makeOfflineTestObservation("d", at.Add(25*time.Hour))
	if c := ReconcilePP(b, unknown); c != OK || len(unknown.Rows) != 0 {
		t.Fatalf("sem carteira conhecida vale 24 h: %v %v", c, unknown.Rows)
	}
}

func aceiteCartCatalog() []equipment.PPPEntry {
	return []equipment.PPPEntry{
		{Kind: "pool", Name: "bloqueados", Ranges: "10.24.0.0/22"},
		{Kind: "pool", Name: "CGNat0", Ranges: "100.66.4.128/26"},
		{Kind: "pool", Name: "corte", Ranges: "10.30.0.10-10.30.0.20,10.31.0.0/24"},
		{Kind: "profile", Name: "SGP-BLOQUEADOS", RemoteAddress: "bloqueados"},
		{Kind: "profile", Name: "Clientes-Bloqueio", RemoteAddress: "corte"},
		{Kind: "profile", Name: "PPPoE_Clientes", RemoteAddress: "CGNat0"},
		{Kind: "secret", Name: "carla", Profile: "SGP-BLOQUEADOS"},
		{Kind: "secret", Name: "duda", Profile: "SGP-PLANO-ID43"},
	}
}

// Bloqueado: sessão ONLINE com IP num pool de bloqueio (nome com "bloq", sem
// diferenciar maiúsculas, ou pool usado por perfil com "bloq"); OFFLINE pelo
// perfil do cadastro. Para ONLINE vale o IP: o cadastro local do SGP atrasa até 6 h.
func TestAceiteCarteiraBloqueadoPeloPoolOuPerfil(t *testing.T) {
	rows := []PPRow{
		aceiteCartRow("ip-bloq", "10.24.1.5"), aceiteCartRow("ip-faixa", "10.30.0.15"),
		aceiteCartRow("ip-lista", "10.31.0.9"), aceiteCartRow("ip-normal", "100.66.4.130"),
		aceiteCartRow("sem-ip", ""), aceiteCartRow("duda", "10.30.0.21"),
		aceiteCartRow("carla", "100.66.4.131"), aceiteCartRow("carla", ""),
	}
	rows[7].State = "OFFLINE"
	MarkBlocked(rows, aceiteCartCatalog())
	want := []bool{true, true, true, false, false, false, false, true}
	for i, r := range rows {
		if r.Blocked != want[i] {
			t.Errorf("%s %q (%s): bloqueado=%v, esperado %v", r.Login, r.Address, r.State, r.Blocked, want[i])
		}
	}
}

func TestAceiteCarteiraCadastroBloqueadoPeloPerfil(t *testing.T) {
	for profile, want := range map[string]bool{
		"SGP-BLOQUEADOS": true, "bloqueio": true, "Clientes-BLOQ": true, "SGP-PLANO-ID3": false, "": false,
	} {
		if got := BlockedSecret(equipment.PPPEntry{Kind: "secret", Name: "x", Profile: profile}); got != want {
			t.Errorf("perfil %q: bloqueado=%v, esperado %v", profile, got, want)
		}
	}
}
