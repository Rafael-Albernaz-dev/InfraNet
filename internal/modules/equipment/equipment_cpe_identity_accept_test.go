package equipment

import "testing"

// Aceite L-CPE-A (Claude, 21/11). Não editar. Copiar para internal/modules/equipment/.
// G1: o IP da CPE segue o login só quando o caller-id é o MAC guardado.
// G2: a chave SSH nova só é aceita sozinha com a prova de MAC no mesmo instante,
// e só fica se o MAC lido depois do login conferir.

const (
	aceiteCPEMAC    = "02:00:5E:00:00:01"
	aceiteCPEOutro  = "02:00:5E:00:00:99"
	aceiteCPEIP     = "198.51.100.10"
	aceiteCPEIPNovo = "198.51.100.40"
)

func aceiteCPERow(state, address, caller string) PPRow {
	return PPRow{Login: "cliente-0001", State: state, Address: address, Caller: caller}
}

func TestAceiteCPEFollowTrocaComMACIgual(t *testing.T) {
	ip, changed := FollowCPELogin(aceiteCPEIP, aceiteCPEMAC, aceiteCPERow("ONLINE", aceiteCPEIPNovo, "02:00:5e:00:00:01"))
	if !changed || ip != aceiteCPEIPNovo {
		t.Fatalf("MAC igual (sem diferenciar maiúsculas) deve trocar o IP: %q %v", ip, changed)
	}
}

func TestAceiteCPEFollowMantemComMACDiferente(t *testing.T) {
	ip, changed := FollowCPELogin(aceiteCPEIP, aceiteCPEMAC, aceiteCPERow("ONLINE", aceiteCPEIPNovo, aceiteCPEOutro))
	if changed || ip != aceiteCPEIP {
		t.Fatalf("caller-id de outro aparelho (Bridge) não troca o IP: %q %v", ip, changed)
	}
}

func TestAceiteCPEFollowMantemSemMACGuardado(t *testing.T) {
	ip, changed := FollowCPELogin(aceiteCPEIP, "", aceiteCPERow("ONLINE", aceiteCPEIPNovo, aceiteCPEMAC))
	if changed || ip != aceiteCPEIP {
		t.Fatalf("sem MAC guardado não troca o IP: %q %v", ip, changed)
	}
}

func TestAceiteCPEFollowMantemOffline(t *testing.T) {
	ip, changed := FollowCPELogin(aceiteCPEIP, aceiteCPEMAC, aceiteCPERow("OFFLINE", aceiteCPEIPNovo, aceiteCPEMAC))
	if changed || ip != aceiteCPEIP {
		t.Fatalf("sessão offline não troca o IP: %q %v", ip, changed)
	}
}

func TestAceiteCPEFollowRecusaIPInvalido(t *testing.T) {
	for _, address := range []string{"", "0.0.0.0", "224.0.0.1", "texto"} {
		ip, changed := FollowCPELogin(aceiteCPEIP, aceiteCPEMAC, aceiteCPERow("ONLINE", address, aceiteCPEMAC))
		if changed || ip != aceiteCPEIP {
			t.Fatalf("IP %q não pode virar o IP da CPE: %q %v", address, ip, changed)
		}
	}
}

func TestAceiteCPEFollowMesmoIPNaoMuda(t *testing.T) {
	ip, changed := FollowCPELogin(aceiteCPEIP, aceiteCPEMAC, aceiteCPERow("ONLINE", aceiteCPEIP, aceiteCPEMAC))
	if changed || ip != aceiteCPEIP {
		t.Fatalf("mesmo IP não é mudança: %q %v", ip, changed)
	}
}

func aceiteCPEProva() AutoTrustEvidence {
	return AutoTrustEvidence{DeviceAddress: aceiteCPEIP, StoredMAC: aceiteCPEMAC, SessionOnline: true,
		SessionAddress: aceiteCPEIP, SessionCaller: aceiteCPEMAC, APHasMAC: true}
}

func TestAceiteCPEChaveAceitaComProvaCompleta(t *testing.T) {
	if !AutoTrustAllowed(aceiteCPEProva()) {
		t.Fatal("sessão no mesmo IP com caller-id e AP conferindo deve permitir a chave nova")
	}
}

func TestAceiteCPEChaveAceitaSoComAP(t *testing.T) {
	e := aceiteCPEProva()
	e.SessionCaller = aceiteCPEOutro
	if !AutoTrustAllowed(e) {
		t.Fatal("em Bridge o caller-id é do roteador; o AP vendo o MAC basta")
	}
}

func TestAceiteCPEChaveAceitaSoComCaller(t *testing.T) {
	e := aceiteCPEProva()
	e.APHasMAC = false
	if !AutoTrustAllowed(e) {
		t.Fatal("caller-id igual ao MAC guardado basta quando o AP não foi lido")
	}
}

func TestAceiteCPEChaveRecusaSemNenhumMAC(t *testing.T) {
	e := aceiteCPEProva()
	e.SessionCaller, e.APHasMAC = aceiteCPEOutro, false
	if AutoTrustAllowed(e) {
		t.Fatal("sem MAC conferindo no AP nem no caller-id, a chave não é aceita sozinha")
	}
}

func TestAceiteCPEChaveRecusaOutroIP(t *testing.T) {
	e := aceiteCPEProva()
	e.SessionAddress = aceiteCPEIPNovo
	if AutoTrustAllowed(e) {
		t.Fatal("a sessão do login em outro IP não prova quem está no IP cadastrado")
	}
}

func TestAceiteCPEChaveRecusaOffline(t *testing.T) {
	e := aceiteCPEProva()
	e.SessionOnline = false
	if AutoTrustAllowed(e) {
		t.Fatal("sessão offline não é prova")
	}
}

func TestAceiteCPEChaveRecusaSemMACGuardado(t *testing.T) {
	for _, mac := range []string{"", "não-é-mac"} {
		e := aceiteCPEProva()
		e.StoredMAC = mac
		if AutoTrustAllowed(e) {
			t.Fatalf("MAC guardado %q: sem MAC guardado o app continua pedindo", mac)
		}
	}
}

func TestAceiteCPEChaveConfirmaMACLido(t *testing.T) {
	if !AutoTrustConfirmed(aceiteCPEMAC, "02:00:5e:00:00:01") {
		t.Fatal("o MAC lido depois do login igual ao guardado confirma a chave")
	}
	if AutoTrustConfirmed(aceiteCPEMAC, aceiteCPEOutro) {
		t.Fatal("MAC lido diferente: descartar a chave e marcar outra antena")
	}
	if AutoTrustConfirmed(aceiteCPEMAC, "") {
		t.Fatal("sem MAC lido não confirma")
	}
}

func TestAceiteCPEModoDaConfianca(t *testing.T) {
	if TrustModeAutomaticMAC != "automatic-mac-proof" {
		t.Fatalf("modo gravado em TrustAcceptance: %q", TrustModeAutomaticMAC)
	}
}
