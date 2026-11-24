package storage

import (
	"context"
	"sync/atomic"
	"testing"

	"infradesktop/internal/modules/equipment"
)

type macEnlaceRemote struct {
	*enlaceRemote
	wlan    string
	outcome equipment.Code
	probes  atomic.Int32
}

func (r *macEnlaceRemote) Inspect(context.Context, equipment.Device) (string, equipment.Code) {
	return "SHA256:synthetic-station", equipment.OK
}

func (r *macEnlaceRemote) ReadRadio(_ context.Context, _ equipment.Device, _, _ string,
	_ equipment.RadioFamily, guard func() equipment.Code,
) (*equipment.RadioReading, equipment.Code) {
	if code := guard(); code != equipment.OK {
		return nil, code
	}
	r.probes.Add(1)
	if r.outcome != equipment.OK {
		return nil, r.outcome
	}
	return &equipment.RadioReading{WirelessMAC: r.wlan, Perspective: "CPE"}, equipment.OK
}

func TestEnlaceWithoutVLANMapUsesSavedRegistrationAndVerifiesWLAN(t *testing.T) {
	f, remote := macEnlaceRoundFixture(t, equipment.OK)
	f.round()
	link := singleMACEnlaceLink(t, f)
	if link.Origin != equipment.LinkOriginMAC || link.AP != f.aps[0] || remote.probes.Load() != 1 {
		t.Fatal("MAC link was not verified and persisted", link, remote.probes.Load())
	}
	if remote.reads[f.aps[0]] != 0 || remote.reads[f.aps[1]] != 0 {
		t.Fatal("the round read an AP even though Registration was stored", remote.reads)
	}
	ctx := context.Background()
	if maps, code := f.j.st.InterfaceAPs(ctx, companyX); code != equipment.OK || len(maps) != 0 {
		t.Fatal("a VLAN map was written", code, maps)
	}
	if events, n, code := f.j.st.ListEvents(ctx, companyX, equipment.EventQuery{
		DeviceID: link.CPE, Kind: equipment.EventCPELinkedByMAC,
	}); code != equipment.OK || n != 1 || events[0].After == "" {
		t.Fatal("verified link event missing", code, n)
	}
}

func TestEnlaceWithoutVLANMapRespectsUnlinkAndAuthRefusal(t *testing.T) {
	t.Run("manual unlink remains in effect", func(t *testing.T) {
		f, remote := macEnlaceRoundFixture(t, equipment.OK)
		f.round()
		link := singleMACEnlaceLink(t, f)
		target, code := f.j.st.ReadPPTarget(context.Background(), companyX, link.CPE, false)
		if code != equipment.OK {
			t.Fatal(code)
		}
		request := equipment.CPEUnlink{Revision: target.Device.Revision, Operation: "synthetic-unlink",
			Pair: equipment.LinkBlock{Concentrator: link.Concentrator, Login: link.Login, CPE: link.CPE}}
		if code := f.j.st.UnlinkCPE(context.Background(), companyX, request); code != equipment.OK {
			t.Fatal(code)
		}
		f.round()
		assertNoMACEnlaceLink(t, f, remote)
	})

}

func assertNoMACEnlaceLink(t *testing.T, f *enlaceFixture, remote *macEnlaceRemote) {
	t.Helper()
	links, code := f.j.st.RadioLinks(context.Background(), companyX, f.target.Device.ID, f.observation.Rows[0].Login)
	if code != equipment.OK || len(links) != 0 || remote.probes.Load() != 1 {
		t.Fatal("unexpected link or retry", code, links, remote.probes.Load())
	}
}

func singleMACEnlaceLink(t *testing.T, f *enlaceFixture) equipment.RadioLink {
	t.Helper()
	links, code := f.j.st.RadioLinks(context.Background(), companyX, f.target.Device.ID, f.observation.Rows[0].Login)
	if code != equipment.OK || len(links) != 1 {
		t.Fatal("expected exactly one MAC link", code, links)
	}
	return links[0]
}

func macEnlaceRoundFixture(t *testing.T, outcome equipment.Code) (*enlaceFixture, *macEnlaceRemote) {
	t.Helper()
	f := newEnlaceFixture(t, 1)
	if code := f.j.st.SetInterfaceAPs(context.Background(), companyX, equipment.InterfaceAPs{
		Concentrator: f.target.Device.ID, Interface: "vlan1004",
	}); code != equipment.OK {
		t.Fatal(code)
	}
	proof := savedCPEBindFixture(t, f)
	remote := &macEnlaceRemote{enlaceRemote: f.remote, wlan: proof.Link.MAC, outcome: outcome}
	f.service.Remote = remote
	return f, remote
}

func TestAPViewShowsConcentratorFromConfirmedMACLinkWithoutCreatingVLANMap(t *testing.T) {
	f, _ := macEnlaceRoundFixture(t, equipment.OK)
	f.round()
	q := equipmentScope(f.j)
	q.Op = "radio.current"
	v, code := f.service.HandleRadio(context.Background(), q, equipment.RadioInput{DeviceID: f.aps[0]})
	if code != equipment.OK || len(v.InterfaceAPs) != 0 || len(v.APConcentrators) != 1 {
		t.Fatalf("expected one observed concentrator and no VLAN mappings: code=%s view=%+v", code, v)
	}
	if got := v.APConcentrators[0]; got.ID != f.target.Device.ID || got.Links != 1 {
		t.Fatal("unexpected source of the AP association", got)
	}
}
