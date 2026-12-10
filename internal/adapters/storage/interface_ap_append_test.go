package storage

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
)

func TestInterfaceAPAppendPreservesExistingAndConcurrentLinks(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	saveAPMapTestCatalog(t, f)
	ctx := context.Background()
	previous := uuid.NewString()
	if code := f.j.st.UpdateEquipment(ctx, companyX, func(st *equipment.State) equipment.Code {
		ap := st.Devices[1]
		ap.ID, ap.Address = previous, "192.0.2.201"
		st.Devices = append(st.Devices, ap)
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	target := equipment.InterfaceAPs{Concentrator: f.target.Device.ID, Interface: "vlan1005", APs: []string{previous}}
	if code := f.j.st.SetInterfaceAPs(ctx, companyX, target); code != equipment.OK {
		t.Fatal(code)
	}
	start := make(chan struct{})
	results := make(chan equipment.Code, 2)
	for _, ap := range f.aps {
		go func() {
			<-start
			q := equipmentScope(f.j)
			q.Op = "radio.set-interface-aps"
			// ignored: the saved projection is read below after both writes.
			_, code := f.service.HandleRadio(ctx, q, equipment.RadioInput{
				MapMove: &equipment.InterfaceAPMove{
					AP: ap, Concentrator: target.Concentrator, To: target.Interface, Append: true,
				},
			})
			results <- code
		}()
	}
	close(start)
	for range f.aps {
		if code := <-results; code != equipment.OK {
			t.Fatal(code)
		}
	}
	ppp := pppoe.New(f.service.Service, nil)
	q := equipmentScope(f.j)
	q.Op = "pppoe.ppp-list"
	servers, code := ppp.HandlePP(ctx, q, equipment.PPInput{PPPQuery: &equipment.PPPQuery{Screen: "servers"}})
	if code != equipment.OK {
		t.Fatal(code)
	}
	for _, server := range servers.Entries {
		if server.Interface == target.Interface && len(server.APDevices) == 3 &&
			server.APDevices[previous] != "" && server.APDevices[f.aps[0]] != "" && server.APDevices[f.aps[1]] != "" {
			return
		}
	}
	t.Fatalf("a preexisting or concurrent link was lost from PPP servers: %+v", servers.Entries)
}
