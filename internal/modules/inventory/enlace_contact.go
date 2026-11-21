package inventory

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"time"
)

// BasicContact keeps the same pin and guarded first-contact adapter on later
// rounds. A refusal is retried after a credential or auth policy change.
func (s *Service) BasicContact(ctx context.Context, profile string, d Device, active func() bool) Code {
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return code
	}
	cr := CredentialByID(&state, d.CredentialID)
	if cr == nil {
		return MissingCredential
	}
	if code := matchingContactTarget(&state, d, cr.Metadata.Revision); code != OK {
		return code
	}
	d = *DeviceByID(&state, d.ID)
	if !BasicContactDue(d, cr.Metadata.Revision, s.Now()) {
		return Changed
	}
	return s.runScheduledContact(ctx, profile, d, *cr, state, active)
}

func BasicContactDue(d Device, credential uint64, now time.Time) bool {
	if !d.Active || d.CredentialID == "" {
		return false
	}
	a := d.LastAttempt
	if a == nil || a.CredentialRevision != credential {
		return true
	}
	if a.Code == equipment.RadioCodeRemoteAuthFailed {
		return a.AuthPolicy < SSHAuthPolicy
	}
	if a.Code == TrustChanged {
		return false
	}
	if a.DeviceRevision != d.Revision {
		return true
	}
	at, err := time.Parse(time.RFC3339Nano, a.At)
	return err == nil && now.Sub(at) >= 10*time.Minute
}
