package inventory

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"time"
)

const SSHAuthPolicy = 1

func ContactDue(device Device, credentialRevision uint64, now time.Time) bool {
	if !CollectionActive(device) || device.Fingerprint != "" || device.CredentialID == "" {
		return false
	}
	attempt := device.LastAttempt
	if attempt == nil || attempt.DeviceRevision != device.Revision || attempt.CredentialRevision != credentialRevision {
		return true
	}
	if attempt.Code == equipment.RadioCodeRemoteAuthFailed {
		return device.Role != equipment.RoleCPE && attempt.AuthPolicy < SSHAuthPolicy
	}
	at, err := time.Parse(time.RFC3339Nano, attempt.At)
	return err == nil && now.Sub(at) >= 10*time.Minute
}

// AutomaticContact is a daemon-only capability; its active-company guard is
// supplied by composition, never by the UI or a network IPC caller.
func (s *Service) AutomaticContact(ctx context.Context, profile string, d Device, active func() bool) Code {
	state, code := s.ContactDevice(ctx, profile, d.ID)
	if code != OK {
		return code
	}
	cr := CredentialByID(&state, d.CredentialID)
	if cr == nil || matchingContactTarget(&state, d, cr.Metadata.Revision) != OK {
		return Changed
	}
	d = *DeviceByID(&state, d.ID)
	if !ContactDue(d, cr.Metadata.Revision, s.Now()) {
		return Changed
	}
	return s.runScheduledContact(ctx, profile, d, *cr, state, active)
}

func (s *Service) runScheduledContact(
	ctx context.Context, profile string, d Device, cr SealedCredential, state State, active func() bool,
) Code {
	finish, reserved := s.reserveContact(profile, d, cr.Metadata.Revision)
	if !reserved {
		return Changed
	}
	outcome, completed := Cancelled, false
	defer func() { finish(outcome, completed) }()
	guard := func() Code {
		if !active() {
			return Changed
		}
		current, code := s.ContactDevice(ctx, profile, d.ID)
		if code != OK {
			return code
		}
		return matchingContactTarget(&current, d, cr.Metadata.Revision)
	}
	result, outcome := s.ProbeFirstContact(ctx, d, cr, state, guard)
	if code := guard(); code != OK {
		return code
	}
	if outcome == Cancelled {
		return outcome
	}
	completed = true
	return s.publishContact(ctx, profile, d, cr.Metadata.Revision, result, outcome)
}

func (s *Service) publishContact(
	ctx context.Context, profile string, d Device, credential uint64, result *equipment.ContactResult, outcome Code,
) Code {
	return s.UpdateContactDevice(ctx, profile, d.ID, func(current *State) Code {
		if code := matchingContactTarget(current, d, credential); code != OK {
			return code
		}
		target := DeviceByID(current, d.ID)
		if outcome == OK {
			if target.Fingerprint == "" {
				acceptContact(target, result, profile, 0, s.Now())
			} else {
				target.Identity, target.Result = result.Observation.Identity, result.Observation
			}
		}
		target.LastAttempt = &Attempt{Code: outcome, State: jobStateForCode(outcome), At: PPTime(s.Now()),
			DeviceRevision: d.Revision, CredentialRevision: credential, AuthPolicy: SSHAuthPolicy}
		return OK
	})
}

func matchingContactTarget(state *State, d Device, revision uint64) Code {
	current := DeviceByID(state, d.ID)
	cr := CredentialByID(state, d.CredentialID)
	if current == nil || !CollectionActive(*current) || current.Revision != d.Revision ||
		current.CredentialID != d.CredentialID || current.Fingerprint != d.Fingerprint ||
		!sameDeviceEndpoint(*current, d) || cr == nil || cr.Metadata.Revision != revision {
		return Revision
	}
	return OK
}

type contactAttempt struct {
	revision, credential uint64
	outcome              Code
	at                   time.Time
	inFlight             bool
}

func (s *Service) AutomaticContactDue(profile string, d Device, credential uint64, now time.Time) bool {
	if !ContactDue(d, credential, now) {
		return false
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.ContactAttempts[profile+":"+d.ID].due(d, credential, now)
}

// NextAutomaticContactAt reports the earliest timestamp when d can next become
// eligible for automatic first contact without an inventory mutation.
func (s *Service) NextAutomaticContactAt(profile string, d Device, credential uint64, now time.Time) (time.Time, bool) {
	if !CollectionActive(d) || d.Fingerprint != "" || d.CredentialID == "" {
		return time.Time{}, false
	}
	if s.AutomaticContactDue(profile, d, credential, now) {
		return now, true
	}
	next, ok := contactRetryAt(d, credential)
	if !ok {
		return time.Time{}, false
	}
	s.Mu.Lock()
	attempt := s.ContactAttempts[profile+":"+d.ID]
	s.Mu.Unlock()
	if attempt.revision == d.Revision && attempt.credential == credential {
		if attempt.outcome == equipment.RadioCodeRemoteAuthFailed {
			return time.Time{}, false
		}
		if attempt.inFlight {
			return now.Add(5 * time.Second), true
		}
		if retry := attempt.at.Add(10 * time.Minute); retry.After(next) {
			next = retry
		}
	}
	return next, true
}

func contactRetryAt(d Device, credential uint64) (time.Time, bool) {
	a := d.LastAttempt
	if a == nil || a.DeviceRevision != d.Revision || a.CredentialRevision != credential {
		return time.Time{}, true
	}
	if a.Code == equipment.RadioCodeRemoteAuthFailed {
		if d.Role != equipment.RoleCPE && a.AuthPolicy < SSHAuthPolicy {
			return time.Time{}, true
		}
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, a.At)
	if err != nil {
		return time.Time{}, false
	}
	return at.Add(10 * time.Minute), true
}

func (a contactAttempt) due(d Device, credential uint64, now time.Time) bool {
	if a.revision != d.Revision || a.credential != credential {
		return true
	}
	if a.outcome == equipment.RadioCodeRemoteAuthFailed {
		return false
	}
	return !a.inFlight && now.Sub(a.at) >= 10*time.Minute
}

func (s *Service) reserveContact(profile string, d Device, credential uint64) (func(Code, bool), bool) {
	key := profile + ":" + d.ID
	s.Mu.Lock()
	defer s.Mu.Unlock()
	previous, exists := s.ContactAttempts[key]
	if !previous.due(d, credential, s.Now()) {
		return nil, false
	}
	reservation := contactAttempt{revision: d.Revision, credential: credential, inFlight: true}
	s.ContactAttempts[key] = reservation
	// A superseding revision can replace the reservation. Its result must win.
	return func(outcome Code, completed bool) {
		s.Mu.Lock()
		defer s.Mu.Unlock()
		if s.ContactAttempts[key] != reservation {
			return
		}
		if completed {
			reservation.inFlight, reservation.outcome, reservation.at = false, outcome, s.Now()
			s.ContactAttempts[key] = reservation
		} else if exists {
			s.ContactAttempts[key] = previous
		} else {
			delete(s.ContactAttempts, key)
		}
	}, true
}
