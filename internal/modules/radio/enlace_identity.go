package radio

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

const cpeEvidenceAge = 15 * time.Second

func needsCPEIdentityReview(d Device, link RadioLink, row PPRow, now time.Time) bool {
	// ignored: only a verified-format MAC makes a recovery candidate.
	_, validMAC := RadioMAC(link.MAC)
	if !validMAC || !CollectionActive(d) || d.Role != RoleCPE || d.Fingerprint == "" {
		return false
	}
	if mismatchingCPESession(d.RadioSummary, link.MAC, row) {
		return d.CPELogin == nil || d.CPELogin.Login == link.Login
	}
	return d.CPELogin != nil && d.CPELogin.Login == link.Login && inventory.CPEIdentityDue(d, now)
}

func (s *Service) recoverCPEIdentity(ctx context.Context, attempt cpeIdentityAttempt) Code {
	d, link, session := attempt.device, attempt.link, attempt.session
	if mismatchingCPESession(d.RadioSummary, link.MAC, session.Row) {
		if fixed, code := s.correctIncompatibleCPE(ctx, attempt); fixed || (code != OK && code != Revision &&
			code != RadioCodeLinkUnconfirmed && code != ObservationIncompatible) {
			return code
		}
		return s.markIncompatibleCPEBinding(ctx, attempt)
	}
	if session.Row.State == "OFFLINE" || (session.Row.State == "ONLINE" && session.Row.Address != d.Address) {
		return s.markCPESearching(ctx, attempt)
	}
	guard := func() Code {
		if !attempt.active() {
			return Changed
		}
		return s.currentCPEProof(ctx, attempt)
	}
	if code := guard(); code != OK {
		return code
	}
	evidence := equipment.AutoTrustEvidence{
		DeviceAddress: d.Address, StoredMAC: link.MAC, SessionOnline: true,
		SessionAddress: session.Row.Address, SessionCaller: session.Row.Caller,
	}
	if !equipment.AutoTrustAllowed(evidence) {
		evidence.APHasMAC = s.readProofFromLinkedAP(ctx, attempt)
	}
	if !equipment.AutoTrustAllowed(evidence) {
		return TrustChanged
	}
	return s.RekeyCPE(ctx, inventory.CPERekeyRequest{
		Profile: attempt.profile, Device: d, Evidence: evidence, Current: guard,
		Proof: equipment.CPEEventProof{
			Concentrator: session.Concentrator, Observation: session.Observation,
			LinkScope: link.Scope, Login: link.Login, WLAN: link.MAC, AP: link.AP,
		},
	})
}

func (s *Service) markIncompatibleCPEBinding(ctx context.Context, attempt cpeIdentityAttempt) Code {
	store, ok := s.Store.(PPStore)
	if !ok || !attempt.active() {
		return Changed
	}
	session := attempt.session
	view, code := store.PPCurrent(ctx, attempt.profile, session.Concentrator)
	if code != OK || !currentCPEObservation(view.Current, session.Observation, s.Now()) {
		return Changed
	}
	if a := attempt.device.LastAttempt; a != nil && a.Code == equipment.RadioCodeCPESearching &&
		a.IdentityMismatch == equipment.CPEIdentityMismatchLink && a.DeviceRevision == attempt.device.Revision {
		return equipment.RadioCodeCPESearching
	}
	return s.Store.UpdateEquipment(ctx, attempt.profile, func(state *State) Code {
		d := device(state, attempt.device.ID)
		if !sameRadioTarget(d, attempt.device) || (d.CPELogin != nil && d.CPELogin.Login != attempt.link.Login) {
			return Revision
		}
		if refusedCPERevision(d, credential(state, d.CredentialID)) {
			return equipment.RadioCodeRemoteAuthFailed
		}
		d.LastAttempt = &Attempt{Code: equipment.RadioCodeCPESearching, At: PPTime(s.Now()),
			IdentityMismatch: equipment.CPEIdentityMismatchLink, DeviceRevision: d.Revision}
		return OK
	})
}

func refusedCPERevision(d *Device, cr *SealedCredential) bool {
	a := d.LastAttempt
	return a != nil && cr != nil && a.Code == equipment.RadioCodeRemoteAuthFailed &&
		a.DeviceRevision == d.Revision && a.CredentialRevision == cr.Metadata.Revision
}

func mismatchingCPESession(summary *equipment.RadioSummary, linkedMAC string, row PPRow) bool {
	if summary == nil || row.State != "ONLINE" || row.Duplicates > 1 {
		return false
	}
	if mismatchingCPEMAC(linkedMAC, summary.WirelessMAC) {
		return true
	}
	return summary.NetworkMode == equipment.CPENetworkRouter && mismatchingCPEMAC(linkedMAC, row.Caller)
}

type cpeIdentityAttempt struct {
	profile string
	device  Device
	link    RadioLink
	session equipment.EnlaceSession
	active  func() bool
}

func (s *Service) currentCPEProof(ctx context.Context, attempt cpeIdentityAttempt) Code {
	store, ok := s.Store.(PPStore)
	if !ok {
		return Unavailable
	}
	session := attempt.session
	view, code := store.PPCurrent(ctx, attempt.profile, session.Concentrator)
	if code != OK {
		return code
	}
	if !currentCPEObservation(view.Current, session.Observation, s.Now()) || session.Row.Duplicates > 1 ||
		rejectedCPEObservation(view, session.Observation) {
		return Changed
	}
	detail, code := store.PPSession(ctx, attempt.profile, PPInput{
		DeviceID: session.Concentrator, ObservationID: session.Observation, RowID: session.Row.ID,
	})
	if code != OK {
		return code
	}
	if len(detail.Rows) != 1 || detail.Rows[0].State != "ONLINE" || detail.Rows[0].Login != attempt.link.Login ||
		detail.Rows[0].Address != attempt.device.Address || detail.Rows[0].Caller != session.Row.Caller ||
		detail.Rows[0].Duplicates > 1 {
		return Changed
	}
	return OK
}

func rejectedCPEObservation(view equipment.PPView, observation string) bool {
	a := view.Attempt
	return a != nil && a.Code != OK && a.ObservationID != observation
}

func currentCPEObservation(o *equipment.PPObservation, id string, now time.Time) bool {
	if o == nil || o.ID != id || o.Quality.Status != "complete" || !o.Quality.MembershipChecked || !o.Quality.Terminated {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, o.Provenance.Ended)
	return err == nil && !now.Before(at) && now.Sub(at) <= cpeEvidenceAge
}

func (s *Service) readProofFromLinkedAP(ctx context.Context, attempt cpeIdentityAttempt) bool {
	state, code := s.Store.ReadEquipment(ctx, attempt.profile)
	if code != OK {
		return false
	}
	ap := device(&state, attempt.link.AP)
	if !validEnlaceAP(ap) || ap.Fingerprint == "" {
		return false
	}
	seen := s.readEnlaceAP(ctx, attempt.profile, *ap, attempt.active)
	if seen.Failed {
		return false
	}
	for _, client := range seen.Clients {
		if client.Interface == attempt.link.Interface && equipment.AutoTrustConfirmed(attempt.link.MAC, client.MAC) &&
			equipment.AutoTrustConfirmed(attempt.link.BSSID, client.BSSID) {
			return true
		}
	}
	return false
}

func (s *Service) markCPESearching(ctx context.Context, attempt cpeIdentityAttempt) Code {
	if !attempt.active() {
		return Changed
	}
	if a := attempt.device.LastAttempt; a == nil || a.Code != TrustChanged {
		return OK
	}
	return s.Store.UpdateEquipment(ctx, attempt.profile, func(state *State) Code {
		d := device(state, attempt.device.ID)
		if !sameRadioTarget(d, attempt.device) || d.LastAttempt == nil {
			return Revision
		}
		if d.LastAttempt.Code == TrustChanged {
			d.LastAttempt.Code = equipment.RadioCodeCPESearching
			d.LastAttempt.IdentityMismatch = equipment.CPEIdentityMismatchKey
		}
		return OK
	})
}
