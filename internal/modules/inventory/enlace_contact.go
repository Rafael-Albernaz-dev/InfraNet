package inventory

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"time"
)

// BasicContact keeps the same pin and guarded first-contact adapter on later
// rounds. The Enlace retry keeps the same configured credential.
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
	if !CollectionActive(d) || d.CredentialID == "" {
		return false
	}
	a := d.LastAttempt
	if a == nil || a.CredentialRevision != credential {
		return true
	}
	if a.Code == equipment.RadioCodeRemoteAuthFailed {
		return a.DeviceRevision != d.Revision || (d.Role != equipment.RoleCPE && a.AuthPolicy < SSHAuthPolicy)
	}
	if CPEContactHasTimedRetry(d, a.Code) {
		at, err := time.Parse(time.RFC3339Nano, a.At)
		return err == nil && now.Sub(at) >= 10*time.Minute
	}
	if a.Code == TrustChanged || a.Code == equipment.RadioCodeCPESearching {
		return false
	}
	if a.DeviceRevision != d.Revision {
		return true
	}
	at, err := time.Parse(time.RFC3339Nano, a.At)
	return err == nil && now.Sub(at) >= 10*time.Minute
}

func CPEContactHasTimedRetry(d Device, code Code) bool {
	if d.Role != equipment.RoleCPE || d.CPELogin == nil {
		return false
	}
	return code == equipment.RadioCodeCPEUnreachable || code == equipment.RadioCodeConnectFailed ||
		code == equipment.RadioCodeDeadlineExceeded || code == equipment.RadioCodeCPEWebDeadline
}
