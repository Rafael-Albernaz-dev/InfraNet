package radio_test

// Aceite L-ENLACE-MAC (Grill 24/11, B1-1 e B2-1): a sessão sem mapa VLAN → AP acha a CPE
// pelo MAC já visto em Clientes, só com leitura recente e MAC em um único AP. O mapa da VLAN
// só é sugerido com 3 logins distintos no mesmo AP e em nenhum outro.
// Escrito por Claude; não editar.

import (
	"infradesktop/internal/modules/radio"
	"testing"
	"time"
)

var agoraMAC = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

func sighting(id string, age time.Duration, macs ...string) radio.APSighting {
	seen := radio.APSeen{AP: id}
	for _, m := range macs {
		seen.Clients = append(seen.Clients, radio.APClient{MAC: m, Signal: "-61 dBm"})
	}
	return radio.APSighting{Seen: seen, At: agoraMAC.Add(-age)}
}

func TestEnlaceMACFindsTheOnlyRecentAP(t *testing.T) {
	got := radio.EnlaceByMAC(macSessao, []radio.APSighting{
		sighting("ap-p02", 2*time.Minute, "02:00:5E:00:00:01"),
		sighting("ap-p03", time.Minute, "02:00:5E:00:00:09"),
	}, agoraMAC)
	if got.State != radio.EnlaceFound || got.AP != "ap-p02" {
		t.Fatalf("MAC visto só no ap-p02 há 2 min deveria achar o ap-p02: %+v", got)
	}
}

func TestEnlaceMACIgnoresStaleReadings(t *testing.T) {
	velho := radio.EnlaceMACMaxAge + time.Second
	got := radio.EnlaceByMAC(macSessao, []radio.APSighting{sighting("ap-p02", velho, "02:00:5E:00:00:01")}, agoraMAC)
	if got.State != radio.EnlaceUnread || got.AP != "" {
		t.Fatalf("leitura mais velha que %s não prova nada: %+v", radio.EnlaceMACMaxAge, got)
	}
	misto := radio.EnlaceByMAC(macSessao, []radio.APSighting{
		sighting("ap-p02", velho, "02:00:5E:00:00:01"),
		sighting("ap-p03", time.Minute, "02:00:5E:00:00:01"),
	}, agoraMAC)
	if misto.State != radio.EnlaceFound || misto.AP != "ap-p03" {
		t.Fatalf("só a leitura recente conta: %+v", misto)
	}
}

func TestEnlaceMACAsksWhenTwoAPsSeeTheMAC(t *testing.T) {
	got := radio.EnlaceByMAC(macSessao, []radio.APSighting{
		sighting("ap-p02", time.Minute, "02:00:5E:00:00:01"),
		sighting("ap-p03", time.Minute, "02:00:5e:00:00:01"),
	}, agoraMAC)
	if got.State != radio.EnlaceTwo || got.AP != "" {
		t.Fatalf("MAC em dois APs recentes pede escolha, nunca vincula sozinho: %+v", got)
	}
	bridge := radio.EnlaceByMAC("roteador-em-bridge", []radio.APSighting{sighting("ap-p02", time.Minute, "02:00:5E:00:00:01")}, agoraMAC)
	if bridge.State != radio.EnlaceNone {
		t.Fatalf("caller-id sem MAC não casa: %+v", bridge)
	}
}

func TestEnlaceMACLinkSurvivesWithoutVLANMap(t *testing.T) {
	link := radio.RadioLink{Origin: radio.LinkOriginMAC, AP: "ap-p02", MAC: "02:00:5E:00:00:01"}
	row := radio.PPRow{Login: "cliente-0001", State: "ONLINE", Caller: macSessao}
	if !radio.CurrentEnlaceAssociation(link, row, nil) {
		t.Fatal("vínculo feito pelo MAC continua valendo sem mapa VLAN → AP")
	}
	row.Caller = "02:00:5e:00:00:02"
	if radio.CurrentEnlaceAssociation(link, row, nil) {
		t.Fatal("MAC da sessão mudou: o vínculo pelo MAC deixa de valer")
	}
}

func TestEnlaceMACSuggestsVLANMapOnlyWithThreeLogins(t *testing.T) {
	visto := func(login, ap string) radio.VLANSighting {
		return radio.VLANSighting{Concentrator: "conc-1", Interface: "vlan120", Login: login, AP: ap}
	}
	key := "conc-1|vlan120"
	dois := radio.SuggestInterfaceAPs([]radio.VLANSighting{visto("a", "ap-p02"), visto("b", "ap-p02"), visto("b", "ap-p02")})
	if _, ok := dois[key]; ok {
		t.Fatalf("2 logins distintos não bastam para sugerir o mapa: %+v", dois)
	}
	tres := radio.SuggestInterfaceAPs([]radio.VLANSighting{visto("a", "ap-p02"), visto("b", "ap-p02"), visto("c", "ap-p02")})
	if tres[key] != "ap-p02" {
		t.Fatalf("3 logins no mesmo AP sugerem ligar vlan120 ao ap-p02: %+v", tres)
	}
	divide := radio.SuggestInterfaceAPs([]radio.VLANSighting{
		visto("a", "ap-p02"), visto("b", "ap-p02"), visto("c", "ap-p02"), visto("d", "ap-p03"),
	})
	if _, ok := divide[key]; ok {
		t.Fatalf("VLAN vista em dois APs não tem sugestão automática: %+v", divide)
	}
}
