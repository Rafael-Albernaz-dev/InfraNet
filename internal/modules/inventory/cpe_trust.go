package inventory

import (
	"context"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

type CPERekeyRequest struct {
	Profile  string
	Device   Device
	Proof    equipment.CPEEventProof
	Evidence equipment.AutoTrustEvidence
	Current  func() Code
}

type cpeCandidateReader interface {
	ReadCPEKeyCandidate(context.Context, Device, string, string, func() Code) (*equipment.RadioReading, Code)
}

func (s *Service) RekeyCPE(ctx context.Context, request CPERekeyRequest) Code {
	if !validCPERekeyRequest(request) {
		return TrustChanged
	}
	state, code := s.Store.ReadEquipment(ctx, request.Profile)
	if code != OK {
		return code
	}
	d := request.Device
	cr := CredentialByID(&state, d.CredentialID)
	if cr == nil || !s.VaultReady(&state) {
		return VaultUnavailable
	}
	remote, ok := s.Remote.(cpeCandidateReader)
	if !ok {
		return Unavailable
	}
	guard := func() Code {
		if code := request.Current(); code != OK {
			return code
		}
		current, code := s.Store.ReadEquipment(ctx, request.Profile)
		if code != OK {
			return code
		}
		return matchingContactTarget(&current, d, cr.Metadata.Revision)
	}
	if code := guard(); code != OK {
		return code
	}
	ctx, cancel := context.WithTimeout(ctx, QueryBudget)
	defer cancel()
	candidate, result, code := s.readCPEKeyProof(ctx, request, state, *cr, remote, guard)
	if code != OK || result == nil {
		return TrustChanged
	}
	// ignored: a missing WLAN identity cannot confirm or disprove the candidate.
	if _, valid := equipment.RadioMAC(result.WirelessMAC); !valid {
		return TrustChanged
	}
	if code := guard(); code != OK {
		return code
	}
	return s.finishCPEKeyAttempt(ctx, cpeKeyResult{request, cr.Metadata.Revision, candidate.Fingerprint, result.WirelessMAC})
}

func (s *Service) readCPEKeyProof(ctx context.Context, request CPERekeyRequest, state State,
	cr SealedCredential, remote cpeCandidateReader, guard func() Code) (Device, *equipment.RadioReading, Code) {
	candidate, code := s.inspectCPEKey(ctx, request.Device)
	if code != OK {
		return candidate, nil, code
	}
	if code := guard(); code != OK {
		return candidate, nil, code
	}
	if code := s.claimCPEIdentityAttempt(ctx, request, cr.Metadata.Revision); code != OK {
		return candidate, nil, code
	}
	secret, code := s.Vault.Open(state.Installation, state.Company, cr.Metadata.ID, cr.Metadata.Revision, cr.Envelope, state.WrappedKey)
	if code != OK {
		return candidate, nil, code
	}
	result, code := remote.ReadCPEKeyCandidate(ctx, candidate, cr.Metadata.User, secret, guard)
	secret = ""
	return candidate, result, code
}

func validCPERekeyRequest(r CPERekeyRequest) bool {
	d := r.Device
	return r.Current != nil && d.Role == equipment.RoleCPE && d.CPELogin != nil && d.Fingerprint != "" &&
		r.Proof.Observation != "" && r.Proof.Login == d.CPELogin.Login &&
		equipment.AutoTrustConfirmed(r.Proof.WLAN, r.Evidence.StoredMAC) &&
		r.Evidence.DeviceAddress == d.Address && equipment.AutoTrustAllowed(r.Evidence)
}

func (s *Service) inspectCPEKey(ctx context.Context, d Device) (Device, Code) {
	d.Fingerprint = ""
	key, code := s.Remote.Inspect(ctx, d)
	if code != OK {
		return d, code
	}
	if !strings.HasPrefix(key, "SHA256:") || len(key) <= len("SHA256:") {
		return d, Invalid
	}
	d.Fingerprint = key
	return d, OK
}

func (s *Service) claimCPEIdentityAttempt(ctx context.Context, r CPERekeyRequest, credential uint64) Code {
	return s.Store.UpdateEquipment(ctx, r.Profile, func(state *State) Code {
		if code := matchingContactTarget(state, r.Device, credential); code != OK {
			return code
		}
		d := DeviceByID(state, r.Device.ID)
		if !CPEIdentityDue(*d, s.Now()) || d.LastAttempt.IdentityObservation == r.Proof.Observation {
			return Changed
		}
		d.LastAttempt.At = PPTime(s.Now())
		d.LastAttempt.DeviceRevision, d.LastAttempt.CredentialRevision = d.Revision, credential
		d.LastAttempt.IdentityObservation = r.Proof.Observation
		return OK
	})
}

func CPEIdentityDue(d Device, now time.Time) bool {
	a := d.LastAttempt
	if a == nil || (a.Code != TrustChanged && a.Code != equipment.RadioCodeCPESearching) {
		return false
	}
	if a.IdentityObservation == "" || a.DeviceRevision != d.Revision {
		return true
	}
	at, err := time.Parse(time.RFC3339Nano, a.At)
	return err == nil && now.Sub(at) >= 10*time.Minute
}

type cpeKeyResult struct {
	request          CPERekeyRequest
	credential       uint64
	key, observedMAC string
}

func (s *Service) finishCPEKeyAttempt(ctx context.Context, result cpeKeyResult) Code {
	r := result.request
	return s.Store.UpdateEquipment(ctx, r.Profile, func(state *State) Code {
		if code := matchingContactTarget(state, r.Device, result.credential); code != OK {
			return code
		}
		d := DeviceByID(state, r.Device.ID)
		if d.LastAttempt == nil || d.LastAttempt.IdentityObservation != r.Proof.Observation {
			return Changed
		}
		if !equipment.AutoTrustConfirmed(r.Proof.WLAN, result.observedMAC) {
			d.LastAttempt.Code = equipment.RadioCodeCPESearching
			d.LastAttempt.IdentityMismatch = equipment.CPEIdentityMismatchMAC
			return OK
		}
		d.LastAttempt = nil
		if d.Fingerprint != result.key {
			saveCPEKey(state, d, result, PPTime(s.Now()))
		}
		return OK
	})
}

func saveCPEKey(state *State, d *Device, result cpeKeyResult, at string) {
	r := result.request
	proof := "Sessão PPPoE no mesmo IP e caller-id igual ao MAC WLAN"
	if r.Evidence.APHasMAC {
		proof = "Sessão PPPoE no mesmo IP e MAC WLAN visto no AP"
	}
	d.Fingerprint, d.TrustOrigin = result.key, equipment.TrustModeAutomaticMAC
	d.TrustAcceptance = &equipment.TrustAcceptance{
		Mode: equipment.TrustModeAutomaticMAC, At: at, Company: r.Profile, DeviceID: d.ID,
		Address: d.Address, Port: d.Port, Revision: d.Revision, Fingerprint: result.key, Proof: proof,
	}
	d.Revision++
	state.PendingEvents = append(state.PendingEvents, equipment.EventRow{
		DeviceID: d.ID, Kind: equipment.EventCPEKeyAccepted, Started: at, Source: equipment.EventSourceCollector,
		Subject: "Chave SSH aceita sozinha", After: proof, CPEProof: &r.Proof,
	})
}
