package storage

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

func TestCPEBindingRejectsOtherWLANAndPreservesRefusedAccess(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	ctx := context.Background()
	effect := savedCPEBindFixture(t, f)
	effect.Reading = &equipment.RadioReading{WirelessMAC: "02:00:00:00:00:22"}
	effect.Device.Fingerprint = "SHA256:synthetic-fingerprint"
	if code := f.j.st.SaveVerifiedCPEBind(ctx, companyX, effect); code != equipment.RadioCodeCPELinkMismatch {
		t.Fatal("other radio was not rejected", code)
	}
	if len(f.devices(t)) != 3 {
		t.Fatal("MAC mismatch left an inventory entry")
	}
	effect.Reading = nil
	effect.Device.Fingerprint = ""
	effect.Device.LastAttempt = &equipment.Attempt{Code: equipment.RadioCodeRemoteAuthFailed,
		At: effect.Link.At, CredentialRevision: effect.CredentialRevision, DeviceRevision: 1}
	if code := f.j.st.SaveVerifiedCPEBind(ctx, companyX, effect); code != equipment.OK {
		t.Fatal("explicit fallback failed", code)
	}
	f.round()
	if f.remote.calls.Load() != 0 {
		t.Fatal("Enlace tried the declined credential")
	}
	_, total, code := f.j.st.ListEvents(ctx, companyX, equipment.EventQuery{DeviceID: effect.Device.ID, Kind: equipment.EventCPEAuthRefused})
	if code != equipment.OK || total != 1 {
		t.Fatalf("missing refusal event, code=%s total=%d", code, total)
	}
}

func savedCPEBindFixture(t *testing.T, f *enlaceFixture) equipment.CPEBindEffect {
	t.Helper()
	return savedCPEBindFixtureForRow(t, f, f.observation.Rows[0])
}

func savedCPEBindFixtureForRow(t *testing.T, f *enlaceFixture, row equipment.PPRow) equipment.CPEBindEffect {
	t.Helper()
	ctx := context.Background()
	ap, code := f.j.st.ReadPPTarget(ctx, companyX, f.aps[0], false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	client := equipment.RadioClient{MAC: row.Caller, Interface: "wlan1", BSSID: "02:00:00:FF:00:01"}
	reading := &equipment.RadioReading{ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6,
		Perspective: "AP", Clients: []equipment.RadioClient{client}}
	now := f.service.Now()
	equipment.StampRadio(reading, ap.Device, ap.Credential.Metadata.Revision, now)
	if code := f.j.st.SaveRadio(ctx, companyX, ap.Device, ap.Credential.Metadata.Revision, reading); code != equipment.OK {
		t.Fatal(code)
	}
	d := equipment.Device{ID: uuid.NewString(), Name: "Antena de teste", Role: equipment.RoleCPE,
		Active: true, Address: row.Address, Port: 22, Transport: equipment.TransportSSH,
		Revision: 1, CredentialID: f.target.Credential.Metadata.ID}
	return equipment.CPEBindEffect{Device: d, CredentialRevision: f.target.Credential.Metadata.Revision,
		Operation: uuid.NewString(), Registration: reading.ID,
		Source: equipment.PPInput{DeviceID: f.target.Device.ID, ObservationID: f.observation.ID, RowID: row.ID},
		Link: equipment.RadioLink{CPE: d.ID, Concentrator: f.target.Device.ID, Login: row.Login, AP: ap.Device.ID,
			MAC: row.Caller, Interface: client.Interface, BSSID: client.BSSID, Scope: equipment.PPScope,
			Origin: "manual", At: equipment.PPTime(now)}}
}

func TestUnlinkDeactivatesInTheSameTransaction(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	f.round()
	ctx := context.Background()
	row := f.observation.Rows[0]
	links, code := f.j.st.RadioLinks(ctx, companyX, f.target.Device.ID, row.Login)
	if code != equipment.OK || len(links) != 1 {
		t.Fatalf("fixture link missing: %s", code)
	}
	link := links[0]
	target, code := f.j.st.ReadPPTarget(ctx, companyX, link.CPE, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	request := equipment.CPEUnlink{Deactivate: true, Revision: target.Device.Revision, Operation: uuid.NewString(),
		Pair: equipment.LinkBlock{Concentrator: link.Concentrator, Login: link.Login, CPE: link.CPE}}
	if code := f.j.st.UnlinkCPE(ctx, companyX, request); code != equipment.OK {
		t.Fatal(code)
	}
	f.round()
	links, code = f.j.st.RadioLinks(ctx, companyX, request.Pair.Concentrator, request.Pair.Login)
	if code != equipment.OK || len(links) != 0 {
		t.Fatal("the round refilled the session after deactivation", code)
	}
	target, code = f.j.st.ReadPPTarget(ctx, companyX, link.CPE, false)
	if code != equipment.OK || target.Device.Active || f.remote.calls.Load() != 1 {
		t.Fatal("the inactive CPE was read", code, f.remote.calls.Load())
	}
}

func TestCPEBindAndUnlinkWithoutPPPoESession(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	ctx := context.Background()
	effect := savedCPEBindFixture(t, f)
	effect.Link.Scope, effect.Link.Concentrator, effect.Link.Login = equipment.APClientLinkScope, effect.Link.AP, ""
	effect.Source = equipment.PPInput{}
	effect.Device.Fingerprint = "SHA256:synthetic-fingerprint"
	effect.Reading = &equipment.RadioReading{ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6,
		WirelessMAC: effect.Link.MAC}
	if code := f.j.st.SaveVerifiedCPEBind(ctx, companyX, effect); code != equipment.OK {
		t.Fatal("AP-only association failed", code)
	}
	links, code := f.j.st.RadioDeviceLinks(ctx, companyX, effect.Link.AP)
	if code != equipment.OK || len(links) != 1 || links[0].Login != "" || links[0].CPE != effect.Device.ID {
		t.Fatal("wrong AP-only association", code, links)
	}
	request := equipment.CPEUnlink{Scope: equipment.APClientLinkScope, Revision: 1, Operation: uuid.NewString(),
		Pair: equipment.LinkBlock{Concentrator: effect.Link.AP, Login: effect.Link.MAC, CPE: effect.Device.ID}}
	if code := f.j.st.UnlinkCPE(ctx, companyX, request); code != equipment.OK {
		t.Fatal("could not remove AP-only association", code)
	}
	links, code = f.j.st.RadioDeviceLinks(ctx, companyX, effect.Device.ID)
	if code != equipment.OK || len(links) != 0 {
		t.Fatal("AP-only association survived unlink", code, links)
	}
}

func TestEnlaceUsesManualAssociationBeforeAnotherRound(t *testing.T) {
	f := newEnlaceFixture(t, 1)
	ctx := context.Background()
	effect := savedCPEBindFixture(t, f)
	effect.Device.Fingerprint = "SHA256:synthetic-fingerprint"
	effect.Reading = &equipment.RadioReading{
		ID: uuid.NewString(), Family: equipment.RadioRouterOSWirelessV6, WirelessMAC: effect.Link.MAC,
	}
	if code := f.j.st.SaveVerifiedCPEBind(ctx, companyX, effect); code != equipment.OK {
		t.Fatal(code)
	}
	q := equipmentScope(f.j)
	q.Op = "radio.enlace"
	view, code := f.service.HandleRadio(ctx, q, equipment.RadioInput{
		DeviceID: f.target.Device.ID, ObservationID: f.observation.ID, RowID: f.observation.Rows[0].ID,
	})
	if code != equipment.OK || view.Enlace == nil || view.Enlace.State != "ready" || view.Enlace.Link == nil ||
		view.Enlace.Link.CPE != effect.Device.ID || view.Enlace.Station == nil || f.remote.calls.Load() != 0 {
		t.Fatalf("persisted association or cached AP station missing: %s %+v", code, view.Enlace)
	}
}
