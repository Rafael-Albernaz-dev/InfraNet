package radio

import (
	"context"

	"infradesktop/internal/modules/equipment"
)

func (s *Service) readStandaloneCPE(ctx context.Context, j *runningJob, d Device, credential uint64) (*RadioReading, Code) {
	profile := j.Command.Scope.Profile
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return nil, code
	}
	current := device(&state, d.ID)
	if !sameRadioTarget(current, d) {
		return nil, Revision
	}
	if !canReadCPEEndpoint(*current) {
		return nil, equipment.RadioCodeCPESearching
	}
	r, code := s.readRadioSide(ctx, j, *current, credential, j.RadioInput.Family)
	if current.CPELogin != nil && code == TrustChanged {
		code = s.authorized(ctx, j.Command, func(uint64) Code {
			return s.recordEnlaceReadFailure(ctx, profile, *current, credential, code)
		})
	}
	return r, code
}

func canReadCPEEndpoint(d Device) bool {
	a := d.LastAttempt
	return a == nil || a.DeviceRevision != d.Revision || a.Code != equipment.RadioCodeCPESearching
}

func mismatchingCPEMAC(expected, actual string) bool {
	stored, storedValid := RadioMAC(expected)
	seen, seenValid := RadioMAC(actual)
	return storedValid && seenValid && stored != seen
}
