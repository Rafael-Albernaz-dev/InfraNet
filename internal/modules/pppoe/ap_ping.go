package pppoe

import (
	"context"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func (s *Service) pingExecutionTarget(ctx context.Context, q Command, in PPInput, source PPTarget) (PPTarget, Code) {
	if in.PingAP == "" {
		return source, OK
	}
	if in.Scope != equipment.PingWindowScope || !access.ValidCompanyID(in.PingAP) {
		return PPTarget{}, Invalid
	}
	store := s.inv.Store.(PPStore)
	ap, code := store.ReadPPTarget(ctx, q.Scope.Profile, in.PingAP, false)
	if code != OK {
		return PPTarget{}, code
	}
	if ap.Device.Role != equipment.RoleAP || !equipment.CollectionActive(ap.Device) || ap.Device.Fingerprint == "" {
		return PPTarget{}, ObservationIncompatible
	}
	return ap, OK
}

func (s *Service) resolveAPPingSelection(ctx context.Context, profile string, in *PPInput) Code {
	if in.PingAP == "" || in.Session == nil {
		return OK
	}
	session, code := s.currentAPPingSession(ctx, profile, in.DeviceID, *in.Session)
	if code != OK {
		return code
	}
	in.ObservationID, in.RowID = session.Observation, session.Row.ID
	return OK
}

func (s *Service) currentAPPingSession(ctx context.Context, profile, concentrator string, id equipment.SessionIdentity,
) (equipment.EnlaceSession, Code) {
	store, ok := s.inv.Store.(equipment.EnlaceStore)
	if !ok {
		return equipment.EnlaceSession{}, Unavailable
	}
	return equipment.CurrentSessionIdentity(ctx, store, profile, concentrator, id)
}

func (s *Service) verifyAPPingRegistration(ctx context.Context, j *RunningJob, check func() Code) Code {
	if j.PPInput.PingAP == "" {
		return OK
	}
	if s.APRegistration == nil {
		return Unavailable
	}
	reading, code := s.APRegistration(ctx, j.Command.Scope.Profile, j.PPInput.PingAP, check)
	if code != OK {
		return code
	}
	if !equipment.FreshAPRegistration(reading, s.inv.Now()) {
		return equipment.APRegistrationFailed
	}
	matches := 0
	for _, client := range reading.Clients {
		if equipment.AutoTrustConfirmed(j.ReadTarget.Ping.Row.Caller, client.MAC) {
			matches++
		}
	}
	if matches != 1 {
		return equipment.CodePingSessionChanged
	}
	return check()
}

func (s *Service) checkAPPingSession(ctx context.Context, j *RunningJob) Code {
	if j.PPInput.PingAP == "" {
		return OK
	}
	identity := equipment.IdentityOfSession(j.ReadTarget.Ping.Row)
	// ignored: the job is pinned to the originally validated destination.
	_, code := s.currentAPPingSession(ctx, j.Command.Scope.Profile, j.PPInput.DeviceID, identity)
	return code
}
