package composition

import (
	"context"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func (s *identityReadSession) ReadAPRegistration(ctx context.Context) (*equipment.RadioReading, equipment.Code) {
	reader, ok := s.ReadSession.(pulse.APRegistrationSession)
	if !ok {
		return nil, equipment.APRegistrationFailed
	}
	target, code := s.verifyLiveTarget(ctx, s.profile)
	if code != equipment.OK {
		return nil, code
	}
	if attempt := target.LastAttempt; attempt != nil && attempt.DeviceRevision == target.Revision &&
		attempt.CredentialRevision == s.target.Credential.Metadata.Revision {
		switch attempt.Code {
		case equipment.RadioCodeRemoteAuthFailed:
			return nil, equipment.APRegistrationAuthFailed
		case equipment.TrustChanged:
			return nil, equipment.TrustChanged
		}
	}
	if store, ok := s.inventory.store.(pulseReadHealthStore); ok &&
		store.IsReadCredentialRefused(ctx, s.profile, target.ID, s.target.Credential.Metadata.Revision) {
		return nil, equipment.APRegistrationAuthFailed
	}
	return reader.ReadAPRegistration(ctx)
}
