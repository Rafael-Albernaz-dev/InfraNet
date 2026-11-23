package radio

import (
	"fmt"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestDivergentAPMapRequiresAMajorityOfUniqueOnlineCallersOnTheSameConcentrator(t *testing.T) {
	binding := equipment.InterfaceAPs{Concentrator: "source", Interface: "vlan1004"}
	clients, byMAC := apMapTestSessions()
	v, found := detectAPMapDivergence("ap", binding, clients, byMAC)
	if !found || v.Matching != 17 || v.Total != 17 || v.From != "vlan1004" || v.To != "vlan1005" {
		t.Fatalf("unexpected divergence: %+v", v)
	}
	for i, client := range clients[:9] {
		session := byMAC[client.MAC][0]
		switch i % 3 {
		case 0:
			session.Row.State = "OFFLINE"
		case 1:
			session.Concentrator = "another"
		case 2:
			byMAC[client.MAC] = append(byMAC[client.MAC], session)
			continue
		}
		byMAC[client.MAC] = []equipment.EnlaceSession{session}
	}
	if _, found = detectAPMapDivergence("ap", binding, clients, byMAC); found {
		t.Fatal("ambiguous, offline, or cross-concentrator rows were counted")
	}
	if _, found = detectAPMapDivergence("ap", binding, clients[15:], byMAC); found {
		t.Fatal("fewer than three stations must not trigger a correction")
	}
}

func apMapTestSessions() ([]RadioClient, map[string][]equipment.EnlaceSession) {
	var clients []RadioClient
	sessions := map[string][]equipment.EnlaceSession{}
	for i := 1; i <= 17; i++ {
		mac := fmt.Sprintf("02:00:00:5E:00:%02X", i)
		clients = append(clients, RadioClient{MAC: mac})
		sessions[mac] = []equipment.EnlaceSession{{Concentrator: "source", Row: PPRow{
			Login: fmt.Sprintf("client-%d", i), Caller: mac, State: "ONLINE",
			Context: &equipment.PPContext{Association: "associated", Interface: "vlan1005"},
		}}}
	}
	return clients, sessions
}
