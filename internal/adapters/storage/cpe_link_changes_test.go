package storage

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

func TestUnlinkBlocksOnlyAutomaticReuseAndManualLinkClearsIt(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	f.round()
	ctx := context.Background()
	store := f.j.st
	row := f.observation.Rows[0]
	links, code := store.RadioLinks(ctx, companyX, f.target.Device.ID, row.Login)
	if code != equipment.OK || len(links) != 1 {
		t.Fatalf("initial link: %s (%d)", code, len(links))
	}
	link := links[0]
	target, code := store.ReadPPTarget(ctx, companyX, link.CPE, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	pair := equipment.LinkBlock{Concentrator: link.Concentrator, Login: link.Login, CPE: link.CPE}
	request := equipment.CPEUnlink{Pair: pair, Revision: target.Device.Revision, Operation: uuid.NewString()}
	for attempt := 0; attempt < 2; attempt++ {
		if code := store.UnlinkCPE(ctx, companyX, request); code != equipment.OK {
			t.Fatal("unlink must be replayable", code)
		}
	}
	f.round()
	assertUnlinkedCPE(t, f, pair, target.Device.Address)
	source := equipment.PPInput{DeviceID: f.target.Device.ID, ObservationID: f.observation.ID, RowID: row.ID}
	if code := store.SaveRadioLink(ctx, companyX, link, uuid.NewString(), source); code != equipment.RadioCodeLinkUnconfirmed {
		t.Fatal("automatic write bypassed the block", code)
	}
	link.Origin = "manual"
	if code := store.SaveRadioLink(ctx, companyX, link, uuid.NewString(), source); code != equipment.OK {
		t.Fatal("manual relink failed", code)
	}
	blocks, code := store.CPELinkBlocks(ctx, companyX)
	if code != equipment.OK || equipment.LinkBlocked(blocks, pair.Concentrator, pair.Login, pair.CPE) {
		t.Fatal("manual relink left the block", code)
	}
}

func assertUnlinkedCPE(t *testing.T, f *enlaceFixture, pair equipment.LinkBlock, address string) {
	t.Helper()
	ctx := context.Background()
	links, code := f.j.st.RadioLinks(ctx, companyX, pair.Concentrator, pair.Login)
	if code != equipment.OK || len(links) != 0 {
		t.Fatal("the round recreated the link", code)
	}
	blocks, code := f.j.st.CPELinkBlocks(ctx, companyX)
	if code != equipment.OK || !equipment.LinkBlocked(blocks, pair.Concentrator, pair.Login, pair.CPE) {
		t.Fatal("pair block missing", code)
	}
	for _, d := range f.devices(t) {
		if d.ID != pair.CPE {
			continue
		}
		if d.CPELogin != nil || !d.Active || d.Address != address {
			t.Fatal("unlink did not preserve the unlinked device")
		}
		return
	}
	t.Fatal("unlink removed the device")
}

func TestRoundMovesAnIncompatibleBindingToTheProvenLogin(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 2)
	ctx := context.Background()
	oldRow, intended := f.observation.Rows[0], f.observation.Rows[1]
	cpe := f.target.Device
	cpe.ID, cpe.Role, cpe.Address, cpe.Fingerprint = uuid.NewString(), equipment.RoleCPE, oldRow.Address, "SHA256:cpe-synthetic"
	if code := f.j.st.UpdateEquipment(ctx, companyX, func(state *equipment.State) equipment.Code {
		state.Devices = append(state.Devices, cpe)
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	old := equipment.RadioLink{Concentrator: f.target.Device.ID, Scope: equipment.PPScope, Login: oldRow.Login,
		CPE: cpe.ID, AP: f.aps[0], MAC: oldRow.Caller, BSSID: "02:00:00:ff:00:01", Interface: "wlan1",
		Origin: "manual", At: equipment.PPTime(f.service.Now())}
	if code := f.j.st.SaveRadioLink(ctx, companyX, old, uuid.NewString(), equipment.PPInput{
		DeviceID: old.Concentrator, ObservationID: f.observation.ID, RowID: oldRow.ID,
	}); code != equipment.OK {
		t.Fatal(code)
	}
	saveCorrectionReadings(t, f, cpe, old, intended)
	oldRow.Address, intended.Address = intended.Address, cpe.Address
	f.publish(t, []equipment.PPRow{oldRow, intended})
	f.round()
	links, code := f.j.st.RadioDeviceLinks(ctx, companyX, cpe.ID)
	if code != equipment.OK || len(links) != 1 || links[0].Login != intended.Login || links[0].MAC != intended.Caller {
		t.Fatalf("proof did not move the binding: code=%s links=%+v", code, links)
	}
	_, total, code := f.j.st.ListEvents(ctx, companyX, equipment.EventQuery{DeviceID: cpe.ID, Kind: equipment.EventCPELinkCorrected})
	if code != equipment.OK || total != 1 {
		t.Fatalf("expected one correction event, code=%s total=%d", code, total)
	}
}

func saveCorrectionReadings(t *testing.T, f *enlaceFixture, cpe equipment.Device, old equipment.RadioLink, row equipment.PPRow) {
	t.Helper()
	ctx := context.Background()
	ap, code := f.j.st.ReadPPTarget(ctx, companyX, old.AP, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	station := &equipment.RadioReading{ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6,
		Perspective: "CPE", WirelessMAC: row.Caller, NetworkMode: equipment.CPENetworkRouter}
	reading := &equipment.RadioReading{ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6,
		Perspective: "AP", Clients: []equipment.RadioClient{{MAC: row.Caller, Interface: old.Interface, BSSID: old.BSSID}}}
	for _, proof := range []struct {
		target  equipment.Device
		reading *equipment.RadioReading
	}{{cpe, station}, {ap.Device, reading}} {
		revision := f.target.Credential.Metadata.Revision
		equipment.StampRadio(proof.reading, proof.target, revision, f.service.Now())
		if code := f.j.st.SaveRadio(ctx, companyX, proof.target, revision, proof.reading); code != equipment.OK {
			t.Fatal(code)
		}
	}
}
