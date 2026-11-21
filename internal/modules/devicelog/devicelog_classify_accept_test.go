package devicelog

import (
	"strings"
	"testing"
)

// Aceite L-LOG (Claude, 19/11). Não editar.
// Formas reais dos logs do .7 (v7), do .31 (v6) e do AP P02, anonimizadas.
// Categoria e severidade vão para a aba Log; Event diz que evento a linha vira.

type aceiteClassCase struct {
	topics, message                    string
	category, severity, event, subject string
}

var aceiteClassCases = []aceiteClassCase{
	{"pppoe,ppp,info", "<pppoe-cliente-0007>: terminating... - peer is not responding",
		CatPPP, SevInfo, EventPPPSession, "cliente-0007"},
	{"l2tp,ppp,info", "VPN-ERP: terminating... - peer is not responding",
		CatPPP, SevInfo, EventVPNDown, "VPN-ERP"},
	{"l2tp,ppp,info", "VPN-ERP: connected", CatPPP, SevInfo, "", ""},
	{"system,error,critical", "login failure for user erp from 192.0.2.250 via api",
		CatAccess, SevError, EventLoginFailure, "erp via api"},
	{"system,info,account", "user tecnico logged in from 192.0.2.10 via winbox",
		CatAccess, SevInfo, EventDeviceAccess, "tecnico"},
	{"system,info,account", "user tecnico logged out from 192.0.2.10 via winbox", CatAccess, SevInfo, "", ""},
	{"system,info", "ppp secret <cliente-0081> removed by script:erp_login_local/action:93233 (/ppp secret remove *862F)",
		CatConfig, SevInfo, EventConfigChange, "script:erp_login_local"},
	{"system,info", "ppp profile <PLANO-ID3> added by ERP", CatConfig, SevInfo, EventConfigChange, "ERP"},
	{"script,error", "script error: failure: secret with the same name already exists",
		CatScript, SevError, EventScriptError, ""},
	{"interface,warning", "ether1 excessive or late collision, link duplex mismatch?",
		CatInterface, SevWarning, EventPortCollision, "ether1"},
	{"interface,info", "ether7 link down", CatInterface, SevInfo, EventPort, "ether7"},
	{"wireless,info", "02:00:5E:00:00:21@wlan1: disconnected, extensive data loss, signal strength -78",
		CatWireless, SevInfo, EventRadioClientDrop, "02:00:5E:00:00:21"},
	{"wireless,info", "02:00:5E:00:00:21@wlan1: connected, signal strength -61", CatWireless, SevInfo, "", ""},
	{"system,error,critical", "router was rebooted without proper shutdown, probably power outage",
		CatSystem, SevError, EventPowerReboot, ""},
	{"dhcp,error", "pool6 refused acquire: bad preferred prefix! (1)", CatDHCP, SevError, "", ""},
	{"route,ospf,info", "neighbor state change to Full", CatRouting, SevInfo, "", ""},
	{"system,info", "item added by tecnico", CatConfig, SevInfo, EventConfigChange, "tecnico"},
	{"ntp,warning", "ntp server not responding", CatSystem, SevWarning, "", ""},
}

func TestAceiteClassificaLinhasReais(t *testing.T) {
	for _, c := range aceiteClassCases {
		got := Classify(c.topics, c.message)
		if got.Category != c.category || got.Severity != c.severity || got.Event != c.event || got.Subject != c.subject {
			t.Errorf("%q: %+v, esperado %s/%s/%q/%q", c.message, got, c.category, c.severity, c.event, c.subject)
		}
	}
}

// Login, nome e comentário de cliente e MAC não saem do computador sem máscara.
func TestAceiteMascaraDadoDeCliente(t *testing.T) {
	msg := `ppp secret <cliente-0081> added by script:erp_login_local (*8666 = /ppp secret add ` +
		`comment="ERP:FULANO DE TAL" disabled=yes name=cliente-0081 profile=PLANO-ID3 service=pppoe)`
	got := Mask(msg)
	for _, leak := range []string{"cliente-0081", "FULANO"} {
		if strings.Contains(got, leak) {
			t.Fatalf("máscara deixou %q: %s", leak, got)
		}
	}
	for _, keep := range []string{"added by script:erp_login_local", "profile=PLANO-ID3"} {
		if !strings.Contains(got, keep) {
			t.Fatalf("máscara tirou %q, que não é dado de cliente: %s", keep, got)
		}
	}
	radio := Mask("02:00:5E:00:00:21@wlan1: disconnected, extensive data loss")
	if strings.Contains(radio, "02:00:5E:00:00:21") || !strings.Contains(radio, "@wlan1: disconnected") {
		t.Fatalf("máscara do MAC errada: %s", radio)
	}
	if ppp := Mask("<pppoe-cliente-0007>: terminating... - peer is not responding"); strings.Contains(ppp, "cliente-0007") ||
		!strings.Contains(ppp, "<pppoe-") {
		t.Fatalf("máscara do login PPPoE errada: %s", ppp)
	}
	if keep := "user tecnico logged in from 192.0.2.10 via winbox"; Mask(keep) != keep {
		t.Fatalf("acesso do técnico não tem dado de cliente: %s", Mask(keep))
	}
}
