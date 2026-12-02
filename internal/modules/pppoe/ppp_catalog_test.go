package pppoe

import (
	"infradesktop/internal/modules/equipment"
	"testing"
)

func TestL2TPSecretAppearsOnlyInItsOwnTable(t *testing.T) {
	catalog := []equipment.PPPEntry{
		{ID: "1", Kind: "secret", Name: "vpn", Service: "l2tp"},
		{ID: "2", Kind: "secret", Name: "ppp", Service: "pppoe"},
	}
	EnrichPPPEntries(catalog, nil)
	regular, _, regularCode := filterPPP(catalog, &equipment.PPPQuery{Screen: "secrets"}, 0, len(catalog))
	vpn, _, vpnCode := filterPPP(catalog, &equipment.PPPQuery{Screen: "l2tp"}, 0, len(catalog))
	if regularCode != OK || vpnCode != OK {
		t.Fatalf("filtering wallet: %s/%s", regularCode, vpnCode)
	}
	if len(regular) != 1 || regular[0].Name != "ppp" || len(vpn) != 1 || vpn[0].Name != "vpn" {
		t.Fatal(regular, vpn)
	}
}
