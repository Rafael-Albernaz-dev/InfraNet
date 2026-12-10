package radio

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (s *Service) EnsureAPRegistration(ctx context.Context, profile, ap string, check func() Code) (*RadioReading, Code) {
	store, ok := s.Store.(RadioStore)
	if !ok {
		return nil, Unavailable
	}
	// ignored: proof only requires the last observed radio state.
	r, _, code := store.RadioCurrent(ctx, profile, ap)
	if code != OK {
		return nil, code
	}
	if r != nil && r.Compatible {
		if !equipment.IsAPRegistration(r) {
			return nil, equipment.RadioCodeLinkUnconfirmed
		}
		if equipment.FreshAPRegistration(r, s.Now()) {
			return r, OK
		}
	}
	return s.refreshAPRegistration(ctx, profile, ap, check)
}

func (s *Service) refreshAPRegistration(ctx context.Context, profile, ap string, check func() Code) (*RadioReading, Code) {
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return nil, code
	}
	d := device(&state, ap)
	if !validEnlaceAP(d) || d.Fingerprint == "" {
		return nil, TrustRequired
	}
	target := *d
	cr := credential(&state, d.CredentialID)
	if cr == nil || !s.VaultReady(&state) {
		return nil, VaultUnavailable
	}
	guard := func() Code {
		if code := check(); code != OK {
			return code
		}
		return s.guardEnlaceAP(ctx, profile, target, cr.Metadata.Revision, func() bool { return ctx.Err() == nil })
	}
	if code = guard(); code != OK {
		return nil, code
	}
	secret, code := s.Vault.Open(state.Installation, state.Company, cr.Metadata.ID, cr.Metadata.Revision, cr.Envelope, state.WrappedKey)
	if code != OK {
		return nil, code
	}
	readCtx, cancel := context.WithTimeout(ctx, QueryBudget)
	defer cancel()
	r, code := s.readIsolatedAPRegistration(readCtx, target, cr.Metadata.User, secret, guard)
	secret = ""
	s.publishAPRegistrationMode(profile, target, cr.Metadata.Revision, code, guard)
	if code != OK {
		if code == RadioCodeRemoteAuthFailed || code == TrustChanged {
			s.RecordAttempt(ctx, profile, target, cr.Metadata.Revision, "", code)
		}
		return nil, equipment.APRegistrationFailure(code)
	}
	if !equipment.IsAPRegistration(r) {
		return nil, equipment.RadioCodeLinkUnconfirmed
	}
	if code = guard(); code != OK {
		return nil, code
	}
	return s.saveAPRegistration(ctx, profile, target, cr.Metadata.Revision, r)
}

func (s *Service) saveAPRegistration(
	ctx context.Context, profile string, target Device, revision uint64, r *RadioReading,
) (*RadioReading, Code) {
	id, code := s.IDs.ID()
	if code != OK {
		return nil, code
	}
	r.ID = id
	StampRadio(r, target, revision, s.Now())
	if store, ok := s.Store.(equipment.RadioRegistrationStore); ok {
		return store.SaveAPRegistration(ctx, profile, target, revision, r)
	}
	return r, OK
}

func (s *Service) readIsolatedAPRegistration(ctx context.Context, d Device, user, secret string, check func() Code) (*RadioReading, Code) {
	remote, ok := s.Remote.(equipment.RadioRegistrationRemote)
	if !ok {
		return nil, Unavailable
	}
	return remote.ReadRadioRegistration(ctx, d, user, secret, check)
}

func freshEnlaceAP(at, now time.Time) bool { return !now.Before(at) && now.Sub(at) < 5*time.Minute }
