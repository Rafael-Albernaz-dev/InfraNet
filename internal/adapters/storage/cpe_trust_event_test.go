package storage

import (
	"context"
	"testing"

	"infradesktop/internal/modules/equipment"
)

type identityRemote struct {
	*enlaceRemote
	observedMAC    string
	candidateReads int
}

func (r *identityRemote) Inspect(_ context.Context, d equipment.Device) (string, equipment.Code) {
	if d.Fingerprint != "" {
		return "", equipment.Invalid
	}
	return "SHA256:validated-candidate", equipment.OK
}

func (r *identityRemote) ReadCPEKeyCandidate(_ context.Context, d equipment.Device, _, _ string,
	guard func() equipment.Code) (*equipment.RadioReading, equipment.Code) {
	if d.Fingerprint != "SHA256:validated-candidate" {
		return nil, equipment.Invalid
	}
	if code := guard(); code != equipment.OK {
		return nil, code
	}
	r.candidateReads++
	return &equipment.RadioReading{WirelessMAC: r.observedMAC}, equipment.OK
}

func TestCPEKeyRotationRequiresTheLiveSessionAndTheReadMAC(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                  string
		wlan                  func(string) string
		offline               bool
		wantReads, wantEvents int
	}{
		{"same identity", func(mac string) string { return mac }, false, 1, 1},
		{"other wireless MAC", func(string) string { return "02:00:5E:01:02:03" }, false, 1, 0},
		{"offline session", func(mac string) string { return mac }, true, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newEnlaceFixture(t, 1)
			f.round()
			before := changedKeyCPE(t, f)
			row := f.observation.Rows[0]
			remote := &identityRemote{enlaceRemote: f.remote, observedMAC: tc.wlan(row.Caller)}
			f.service.Remote = remote
			if tc.offline {
				f.publish(t, nil)
			}
			f.round()
			f.round()
			if remote.candidateReads != tc.wantReads {
				t.Fatalf("candidate reads = %d, expected %d", remote.candidateReads, tc.wantReads)
			}
			assertCPEKeyOutcome(t, f, before, tc.wantEvents)
		})
	}
}

func changedKeyCPE(t *testing.T, f *enlaceFixture) equipment.Device {
	t.Helper()
	var before equipment.Device
	if code := f.j.st.UpdateEquipment(context.Background(), companyX, func(state *equipment.State) equipment.Code {
		for i := range state.Devices {
			d := &state.Devices[i]
			if d.CPELogin != nil {
				d.LastAttempt = &equipment.Attempt{Code: equipment.TrustChanged, DeviceRevision: d.Revision,
					CredentialRevision: state.Credentials[0].Metadata.Revision}
				before = *d
				return equipment.OK
			}
		}
		return equipment.Invalid
	}); code != equipment.OK {
		t.Fatal(code)
	}
	return before
}

func assertCPEKeyOutcome(t *testing.T, f *enlaceFixture, before equipment.Device, wantEvents int) {
	t.Helper()
	events, total, code := f.j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{
		DeviceID: before.ID, Kind: equipment.EventCPEKeyAccepted,
	})
	if code != equipment.OK || total != wantEvents || len(events) != wantEvents {
		t.Fatalf("events = %d, expected %d (%s)", total, wantEvents, code)
	}
	for _, d := range f.devices(t) {
		if d.ID != before.ID {
			continue
		}
		if wantEvents == 1 {
			if d.Fingerprint != "SHA256:validated-candidate" || d.Revision != before.Revision+1 ||
				d.TrustAcceptance == nil || d.TrustAcceptance.Mode != equipment.TrustModeAutomaticMAC ||
				events[0].After != d.TrustAcceptance.Proof {
				t.Fatal("verified key and event did not commit together")
			}
		} else if d.Fingerprint != before.Fingerprint || d.LastAttempt == nil ||
			d.LastAttempt.Code != equipment.RadioCodeCPESearching {
			t.Fatal("mismatched CPE did not keep its original key and transition to searching")
		}
		return
	}
	t.Fatal("CPE disappeared")
}
