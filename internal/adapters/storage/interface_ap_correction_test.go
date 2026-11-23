package storage

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

func TestInterfaceAPCorrectionMovesOnlyTheSelectedAP(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 17)
	ctx := context.Background()
	prepareAPMapDivergenceFixture(t, f)
	warning, code := f.j.st.APMapDivergence(ctx, companyX, f.aps[0])
	if code != equipment.OK || warning == nil || warning.Matching != 17 || warning.Total != 17 ||
		warning.From != "vlan1004" || warning.To != "vlan1005" {
		t.Fatalf("the round did not identify the 17 stations on the wrong interface: %+v, %s", warning, code)
	}
	links, blocks := interfaceLinkState(t, f)
	move := warning.InterfaceAPMove
	move.Operation = uuid.NewString()
	revision := move.Revision
	if code := f.j.st.CorrectInterfaceAP(ctx, companyX, move); code != equipment.OK {
		t.Fatal(code)
	}
	after, code := f.j.st.InterfaceAPRevision(ctx, companyX)
	if code != equipment.OK || after != revision+1 {
		t.Fatalf("revision did not advance: %d, %s", after, code)
	}
	if code := f.j.st.CorrectInterfaceAP(ctx, companyX, move); code != equipment.OK {
		t.Fatalf("receipt could not be replayed: %s", code)
	}
	move.Operation = uuid.NewString()
	if code := f.j.st.CorrectInterfaceAP(ctx, companyX, move); code != equipment.Revision {
		t.Fatalf("stale edit was accepted: %s", code)
	}
	assertAPMapCorrectionEffects(t, f, links, blocks)
}

func assertAPMapCorrectionEffects(t *testing.T, f *enlaceFixture, links []equipment.RadioLink, blocks []equipment.LinkBlock) {
	t.Helper()
	ctx := context.Background()
	bindings, code := f.j.st.InterfaceAPs(ctx, companyX)
	if code != equipment.OK || len(bindings) != 2 || !reflect.DeepEqual(bindings[0].APs, f.aps[1:]) ||
		!reflect.DeepEqual(bindings[1].APs, f.aps[:1]) {
		t.Fatalf("unexpected mapping: %+v, %s", bindings, code)
	}
	nextLinks, nextBlocks := interfaceLinkState(t, f)
	if !reflect.DeepEqual(links, nextLinks) || !reflect.DeepEqual(blocks, nextBlocks) {
		t.Fatal("mapping correction changed radio links or unlink blocks")
	}
	f.round()
	finalLinks, finalBlocks := interfaceLinkState(t, f)
	if len(finalLinks) != 16 || !reflect.DeepEqual(blocks, finalBlocks) || !containsAPMapManualLink(finalLinks, links[0]) {
		t.Fatalf("Enlace after correction: %d links, %d blocks", len(finalLinks), len(finalBlocks))
	}
}

func prepareAPMapDivergenceFixture(t *testing.T, f *enlaceFixture) {
	t.Helper()
	ctx := context.Background()
	rows := append([]equipment.PPRow{}, f.observation.Rows...)
	block := saveAPMapManualLink(t, f, rows[0])
	saveAPMapManualLink(t, f, rows[len(rows)-1])
	pair := equipment.LinkBlock{CPE: block.CPE, Login: block.Login, Concentrator: block.Concentrator}
	unlink := equipment.CPEUnlink{Operation: uuid.NewString(), Pair: pair, Revision: 1}
	if code := f.j.st.UnlinkCPE(ctx, companyX, unlink); code != equipment.OK {
		t.Fatal(code)
	}
	saveAPMapTestCatalog(t, f)
	var clients []equipment.RadioClient
	for i, row := range rows {
		rows[i].Context = &equipment.PPContext{Association: "associated", Service: "vlan1005"}
		clients = append(clients, equipment.RadioClient{MAC: row.Caller, Interface: "wlan1", BSSID: "02:00:00:FF:00:01"})
	}
	f.publish(t, rows)
	ap, code := f.j.st.ReadPPTarget(ctx, companyX, f.aps[0], false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	r := &equipment.RadioReading{ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP", Clients: clients}
	equipment.StampRadio(r, ap.Device, ap.Credential.Metadata.Revision, time.Now())
	if code := f.j.st.SaveRadio(ctx, companyX, ap.Device, ap.Credential.Metadata.Revision, r); code != equipment.OK {
		t.Fatal(code)
	}
	f.round()
}

func saveAPMapManualLink(t *testing.T, f *enlaceFixture, row equipment.PPRow) equipment.RadioLink {
	t.Helper()
	effect := savedCPEBindFixtureForRow(t, f, row)
	effect.Device.Fingerprint = "SHA256:synthetic-fingerprint"
	effect.Reading = &equipment.RadioReading{
		ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6, WirelessMAC: effect.Link.MAC,
	}
	if code := f.j.st.SaveVerifiedCPEBind(context.Background(), companyX, effect); code != equipment.OK {
		t.Fatal(code)
	}
	return effect.Link
}

func interfaceLinkState(t *testing.T, f *enlaceFixture) ([]equipment.RadioLink, []equipment.LinkBlock) {
	t.Helper()
	ctx := context.Background()
	var links []equipment.RadioLink
	for _, row := range f.observation.Rows {
		batch, code := f.j.st.RadioLinks(ctx, companyX, f.target.Device.ID, row.Login)
		if code != equipment.OK {
			t.Fatal(code)
		}
		links = append(links, batch...)
	}
	blocks, code := f.j.st.CPELinkBlocks(ctx, companyX)
	if code != equipment.OK || len(blocks) != 1 || len(links) == 0 {
		t.Fatalf("fixture requires links and a block: %s", code)
	}
	return links, blocks
}

func containsAPMapManualLink(links []equipment.RadioLink, manual equipment.RadioLink) bool {
	for _, link := range links {
		if link.Origin == "manual" && reflect.DeepEqual(link, manual) {
			return true
		}
	}
	return false
}

func saveAPMapTestCatalog(t *testing.T, f *enlaceFixture) {
	t.Helper()
	var rows []equipment.PPReadRow
	for _, name := range []string{"vlan1004", "vlan1005"} {
		rows = append(rows, equipment.PPReadRow{Entry: &equipment.PPPEntry{
			ID: name, Kind: "server", DeviceID: f.target.Device.ID, Name: name, Service: name, Interface: name,
		}})
	}
	result := &equipment.PPReadResult{Scope: equipment.PPPCatalogScope, Ended: equipment.PPTime(time.Now()), Rows: rows}
	if code := f.j.st.SavePPPCatalog(context.Background(), companyX, f.target.Device,
		f.target.Credential.Metadata.Revision, result); code != equipment.OK {
		t.Fatal(code)
	}
}
