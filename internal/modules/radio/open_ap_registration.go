package radio

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

type openAPRegistrationSource interface {
	OpenAPRegistration(context.Context, string, string) (*RadioReading, Code)
}

func (s *Service) refreshOpenAPRegistration(ctx context.Context, profile string, d Device, check func() Code) (*RadioReading, Code) {
	source, ok := s.Live.(openAPRegistrationSource)
	if !ok {
		return s.refreshAPRegistration(ctx, profile, d.ID, check)
	}
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return nil, code
	}
	current := device(&state, d.ID)
	if current == nil || current.Revision != d.Revision {
		return nil, Revision
	}
	cr := credential(&state, current.CredentialID)
	if cr == nil {
		return nil, VaultUnavailable
	}
	revision := cr.Metadata.Revision
	if stoppedRadioRefresh(*current, revision) {
		return nil, equipment.APRegistrationFailure(current.LastAttempt.Code)
	}
	if code = check(); code != OK {
		return nil, code
	}
	r, code := source.OpenAPRegistration(ctx, profile, d.ID)
	s.publishAPRegistrationMode(profile, *current, revision, code, check)
	if code != OK {
		return nil, code
	}
	if code = check(); code != OK {
		return nil, code
	}
	return s.saveOpenAPRegistration(ctx, profile, *current, revision, r)
}

func (s *Service) saveOpenAPRegistration(
	ctx context.Context, profile string, d Device, revision uint64, r *RadioReading,
) (*RadioReading, Code) {
	at, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(r))
	if err != nil {
		return nil, equipment.APRegistrationFailed
	}
	copy := cloneAPRegistration(r)
	id, code := s.IDs.ID()
	if code != OK {
		return nil, code
	}
	copy.ID = id
	StampRadio(&copy, d, revision, at)
	if store, ok := s.Store.(equipment.RadioRegistrationStore); ok {
		result, code := store.SaveAPRegistration(ctx, profile, d, revision, &copy)
		if code == Revision {
			return s.findSavedAPRegistration(ctx, profile, d.ID, r.At)
		}
		return result, code
	}
	return &copy, OK
}

func (s *Service) findSavedAPRegistration(ctx context.Context, profile, id, at string) (*RadioReading, Code) {
	if store, ok := s.Store.(RadioStore); ok {
		// ignored: a competing read's current sample needs no display preferences.
		r, _, code := store.RadioCurrent(ctx, profile, id)
		if code == OK && equipment.IsAPRegistration(r) && r.Compatible && equipment.APRegistrationAt(r) == at {
			return r, OK
		}
	}
	return nil, Revision
}

func cloneAPRegistration(r *RadioReading) RadioReading {
	copy := *r
	copy.Metrics = append([]equipment.RadioMetric(nil), r.Metrics...)
	copy.Interfaces = append([]equipment.RadioInterface(nil), r.Interfaces...)
	for i := range copy.Interfaces {
		iface := &copy.Interfaces[i]
		iface.Metrics = append([]equipment.RadioMetric(nil), iface.Metrics...)
		iface.PowerMetrics = append([]equipment.RadioMetric(nil), iface.PowerMetrics...)
	}
	copy.Clients = append([]equipment.RadioClient(nil), r.Clients...)
	for i := range copy.Clients {
		copy.Clients[i].Metrics = append([]equipment.RadioMetric(nil), r.Clients[i].Metrics...)
	}
	return copy
}
