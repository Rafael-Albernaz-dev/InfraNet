package radio

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

type cpeCorrectionStore interface {
	equipment.EnlaceStore
	equipment.CPELinkStore
	RadioStore
}

func (s *Service) correctIncompatibleCPE(ctx context.Context, attempt cpeIdentityAttempt) (bool, Code) {
	store, ok := s.Store.(cpeCorrectionStore)
	if !ok || !attempt.active() {
		return false, OK
	}
	d, old := attempt.device, attempt.link
	// ignored: proof uses the reading itself, independently of driver preferences.
	reading, _, code := store.RadioCurrent(ctx, attempt.profile, d.ID)
	if code != OK || !matchesCPEProofReading(reading, d) {
		return false, OK
	}
	current, code := store.EnlaceSessions(ctx, attempt.profile)
	if code != OK {
		return false, code
	}
	proven, found := equipment.ProvenCPELogin(d.Address, reading.WirelessMAC, current)
	if !found || (proven.Concentrator == old.Concentrator && proven.Row.Login == old.Login) || !attempt.active() {
		return false, OK
	}
	proof, ok := s.cpeCorrectionProof(ctx, attempt.profile, proven, old)
	if !ok {
		return false, OK
	}
	next := cpeCorrectionLink(old, proven, proof, PPTime(s.Now()))
	code = store.CorrectCPELink(ctx, attempt.profile, equipment.CPELinkCorrection{
		Previous: old, Next: next, Revision: d.Revision, ReadingID: reading.ID,
		Source: PPInput{DeviceID: proven.Concentrator, ObservationID: proven.Observation, RowID: proven.Row.ID},
	})
	return code == OK, code
}

func cpeCorrectionLink(old RadioLink, session equipment.EnlaceSession, proof EnlaceChoice, at string) RadioLink {
	next := old
	next.Concentrator, next.Login, next.PPPInterface = session.Concentrator, session.Row.Login, enlaceInterface(session.Row)
	next.MAC, next.Interface, next.BSSID = proof.MAC, proof.Interface, proof.BSSID
	next.At, next.Evidence = at, "IP da sessão e caller-id conferem com a CPE lida"
	return next
}

func matchesCPEProofReading(reading *RadioReading, d Device) bool {
	return reading != nil && reading.Compatible && reading.Address == d.Address && reading.Revision == d.Revision
}

func (s *Service) cpeCorrectionProof(ctx context.Context, profile string,
	session equipment.EnlaceSession, old RadioLink,
) (EnlaceChoice, bool) {
	pp, ok := s.Store.(PPStore)
	if !ok {
		return EnlaceChoice{}, false
	}
	view, code := pp.PPCurrent(ctx, profile, session.Concentrator)
	if code != OK || !currentCPEObservation(view.Current, session.Observation, s.Now()) ||
		rejectedCPEObservation(view, session.Observation) {
		return EnlaceChoice{}, false
	}
	store, ok := s.Store.(RadioStore)
	if !ok {
		return EnlaceChoice{}, false
	}
	// ignored: AP recognition uses its compatible Registration reading.
	reading, _, code := store.RadioCurrent(ctx, profile, old.AP)
	if code != OK || reading == nil || !reading.Compatible {
		return EnlaceChoice{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, reading.At)
	if err != nil || !freshEnlaceAP(at, s.Now()) {
		return EnlaceChoice{}, false
	}
	return chosenEnlaceAP(EnlaceMatch(session.Row.Caller, []APSeen{seenRadioAP(old.AP, reading)}), "")
}
