package radio

import (
	"context"

	"infradesktop/internal/modules/equipment"
)

func (s *Service) switchCPELogin(ctx context.Context, q Command, in RadioInput, v *RadioView) Code {
	if !validCPELoginSwitch(in.Unlink) {
		return Invalid
	}
	store, ok := s.Store.(cpeCorrectionStore)
	if !ok {
		return Unavailable
	}
	row, code := s.radioRow(ctx, q, in)
	if code != OK {
		return code
	}
	if row == nil || row.Duplicates > 1 {
		return ObservationIncompatible
	}
	profile, request := q.Scope.Profile, *in.Unlink
	old, code := currentCPESwitchLink(ctx, store, profile, request)
	if code != OK {
		return code
	}
	// ignored: identity proof is in the compatible reading, independently of driver preferences.
	reading, _, code := store.RadioCurrent(ctx, profile, old.CPE)
	if code != OK {
		return code
	}
	if reading == nil || !reading.Compatible || reading.Revision != request.Revision ||
		!equipment.AutoTrustConfirmed(reading.WirelessMAC, row.Caller) {
		return equipment.RadioCodeCPELinkMismatch
	}
	session := equipment.EnlaceSession{Concentrator: in.DeviceID, Observation: in.ObservationID, Row: *row}
	proof, ok := s.cpeCorrectionProof(ctx, profile, session, old)
	if !ok {
		return RadioCodeLinkUnconfirmed
	}
	next := cpeCorrectionLink(old, session, proof, PPTime(s.Now()))
	next.Origin, next.Evidence = "manual", "MAC WLAN, caller-id e Registration conferem"
	code = store.CorrectCPELink(ctx, profile, equipment.CPELinkCorrection{
		ManualOperation: request.Operation, Previous: old, Next: next, Revision: request.Revision,
		ReadingID: reading.ID, Source: radioLinkSource(in),
	})
	if code == OK {
		v.Link = &next
	}
	return code
}

func validCPELoginSwitch(in *equipment.CPEUnlink) bool {
	return validCPELinkChange(in) && !in.Deactivate && in.Scope != equipment.APClientLinkScope
}

func currentCPESwitchLink(ctx context.Context, store RadioStore, profile string, request equipment.CPEUnlink) (RadioLink, Code) {
	pair := request.Pair
	links, code := store.RadioLinks(ctx, profile, pair.Concentrator, pair.Login)
	if code != OK {
		return RadioLink{}, code
	}
	if len(links) != 1 || links[0].CPE != pair.CPE {
		return RadioLink{}, Revision
	}
	return links[0], OK
}
