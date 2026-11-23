package equipment

import "testing"

// Aceite L-CPE-D (Claude, 22/11). Não editar. Copiar para internal/modules/equipment/.
// D5: desvincular bloqueia só aquele par CPE ↔ login no pareamento automático.
// AP › Clientes: o login sai do caller-id em qualquer concentrador, só com resposta única.
// D1: o vínculo é corrigido sozinho só com prova (IP da CPE = IP da sessão e caller-id = MAC da WLAN lido).

const (
	aceiteDMAC1 = "02:00:5E:00:01:20"
	aceiteDMAC2 = "02:00:5E:00:01:21"
	aceiteDIP1  = "198.51.100.120"
	aceiteDIP2  = "198.51.100.121"
)

func aceiteDSess(conc, login, state, address, caller string, dup int) EnlaceSession {
	return EnlaceSession{Concentrator: conc, Observation: "obs-1",
		Row: PPRow{Login: login, State: state, Address: address, Caller: caller, Duplicates: dup}}
}

func TestAceiteDBloqueioSoDoParDesvinculado(t *testing.T) {
	blocks := []LinkBlock{{Concentrator: "conc-1", Login: "cliente-0002", CPE: "cpe-1"}}
	if !LinkBlocked(blocks, "conc-1", "cliente-0002", "cpe-1") {
		t.Fatal("o par desvinculado não pode voltar sozinho")
	}
	others := [][3]string{{"conc-1", "cliente-0001", "cpe-1"}, {"conc-1", "cliente-0002", "cpe-2"}, {"conc-2", "cliente-0002", "cpe-1"}}
	for _, c := range others {
		if LinkBlocked(blocks, c[0], c[1], c[2]) {
			t.Fatalf("outro par segue normal: %v", c)
		}
	}
	if LinkBlocked(nil, "conc-1", "cliente-0002", "cpe-1") {
		t.Fatal("sem bloqueio, nada é bloqueado")
	}
}

func TestAceiteDLoginPeloCallerEmQualquerConcentrador(t *testing.T) {
	sessions := []EnlaceSession{
		aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, "02:00:5e:00:01:20", 1),
		aceiteDSess("conc-2", "cliente-0002", "ONLINE", aceiteDIP2, aceiteDMAC2, 1),
	}
	got, ok := LoginByCaller(aceiteDMAC1, sessions)
	if !ok || got.Row.Login != "cliente-0001" || got.Concentrator != "conc-1" {
		t.Fatalf("MAC igual sem diferenciar maiúsculas acha o login: %+v %v", got, ok)
	}
	got, ok = LoginByCaller(aceiteDMAC2, sessions)
	if !ok || got.Concentrator != "conc-2" {
		t.Fatalf("o login vem de qualquer concentrador do perfil: %+v %v", got, ok)
	}
}

func TestAceiteDLoginPeloCallerSoComRespostaUnica(t *testing.T) {
	cases := map[string][]EnlaceSession{
		"offline": {aceiteDSess("conc-1", "cliente-0001", "OFFLINE", aceiteDIP1, aceiteDMAC1, 1)},
		"dois concentradores": {aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, aceiteDMAC1, 1),
			aceiteDSess("conc-2", "cliente-0009", "ONLINE", aceiteDIP2, aceiteDMAC1, 1)},
		"sessão duplicada": {aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, aceiteDMAC1, 2)},
		"vazio":            nil,
	}
	for name, sessions := range cases {
		if got, ok := LoginByCaller(aceiteDMAC1, sessions); ok {
			t.Fatalf("%s: não pode apontar login: %+v", name, got)
		}
	}
	if _, ok := LoginByCaller("texto", []EnlaceSession{aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, "texto", 1)}); ok {
		t.Fatal("MAC inválido não acha login")
	}
}

// Caso real da L-CPE-D, com dados genéricos: a CPE do IP .120 estava ligada ao login da .121.
func TestAceiteDProvaCorrigeOVinculoTrocado(t *testing.T) {
	sessions := []EnlaceSession{
		aceiteDSess("conc-1", "cliente-0002", "ONLINE", aceiteDIP2, aceiteDMAC2, 1),
		aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, "02:00:5e:00:01:20", 1),
	}
	got, ok := ProvenCPELogin(aceiteDIP1, aceiteDMAC1, sessions)
	if !ok || got.Row.Login != "cliente-0001" {
		t.Fatalf("IP e caller-id da CPE provam o login certo: %+v %v", got, ok)
	}
}

func TestAceiteDSemProvaNaoCorrige(t *testing.T) {
	cases := map[string][]EnlaceSession{
		"bridge: caller-id é o roteador": {aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, aceiteDMAC2, 1)},
		"caller certo, IP de outra":      {aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP2, aceiteDMAC1, 1)},
		"offline":                        {aceiteDSess("conc-1", "cliente-0001", "OFFLINE", aceiteDIP1, aceiteDMAC1, 1)},
		"duplicada":                      {aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, aceiteDMAC1, 2)},
		"duas sessões no mesmo IP": {aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, aceiteDMAC1, 1),
			aceiteDSess("conc-2", "cliente-0003", "ONLINE", aceiteDIP1, aceiteDMAC1, 1)},
	}
	for name, sessions := range cases {
		if got, ok := ProvenCPELogin(aceiteDIP1, aceiteDMAC1, sessions); ok {
			t.Fatalf("%s: sem prova completa não corrige: %+v", name, got)
		}
	}
	one := []EnlaceSession{aceiteDSess("conc-1", "cliente-0001", "ONLINE", aceiteDIP1, aceiteDMAC1, 1)}
	if _, ok := ProvenCPELogin(aceiteDIP1, "", one); ok {
		t.Fatal("sem MAC da WLAN lido, não há prova")
	}
}
