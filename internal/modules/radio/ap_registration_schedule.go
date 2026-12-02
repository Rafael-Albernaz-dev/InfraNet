package radio

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

const apRegistrationCheckInterval = 5 * time.Second

type apRegistrationWindow struct {
	deviceRevision, credentialRevision uint64
	next                               time.Time
}

type apRegistrationSchedule map[string]apRegistrationWindow

type equipmentSeqStore interface {
	EquipmentModSeq(string) uint64
}

type apRegistrationCache struct {
	profile  string
	seq      uint64
	ready    bool
	earliest time.Time
}

// RunAPRegistration keeps the MAC evidence current even with the desktop closed.
func (s *Service) RunAPRegistration(ctx context.Context, active func() (string, bool), report func(string, time.Duration, Code)) {
	ticker := time.NewTicker(apRegistrationCheckInterval)
	defer ticker.Stop()
	schedule := make(apRegistrationSchedule)
	var cache apRegistrationCache
	for {
		if profile, ok := active(); ok {
			if profile != cache.profile {
				clear(schedule)
				cache = apRegistrationCache{profile: profile}
			}
			s.runAPRegistrationTick(ctx, profile, active, report, schedule, &cache)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) runAPRegistrationTick(
	ctx context.Context, profile string, active func() (string, bool),
	report func(string, time.Duration, Code), schedule apRegistrationSchedule, cache *apRegistrationCache,
) {
	seqStore, hasSeq := s.Store.(equipmentSeqStore)
	var seq uint64
	if hasSeq {
		seq = seqStore.EquipmentModSeq(profile)
		if cache.ready && cache.seq == seq && !cache.earliest.IsZero() && s.Now().Before(cache.earliest) {
			return
		}
	}
	guard := func() Code {
		current, ok := active()
		if !ok || current != profile || ctx.Err() != nil {
			return Changed
		}
		return OK
	}
	earliest := s.refreshDueAPs(ctx, profile, guard, report, schedule)
	if hasSeq {
		cache.seq, cache.ready, cache.earliest = seq, !earliest.IsZero(), earliest
	}
}

func (s *Service) refreshDueAPs(
	ctx context.Context, profile string, guard func() Code, report func(string, time.Duration, Code), schedule apRegistrationSchedule,
) time.Time {
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK || !s.VaultReady(&state) {
		return time.Time{}
	}
	var earliest time.Time
	hasEligible := false
	for _, d := range state.Devices {
		if !validEnlaceAP(&d) || d.Fingerprint == "" {
			continue
		}
		cr := credential(&state, d.CredentialID)
		if cr == nil || stoppedRadioRefresh(d, cr.Metadata.Revision) {
			continue
		}
		hasEligible = true
		window := schedule[d.ID]
		if window.deviceRevision == d.Revision && window.credentialRevision == cr.Metadata.Revision && s.Now().Before(window.next) {
			earliest = earlierTime(earliest, window.next)
			continue
		}
		if guard() != OK {
			return time.Time{}
		}
		next := s.refreshDueAP(ctx, profile, d, guard, report)
		schedule[d.ID] = apRegistrationWindow{
			deviceRevision: d.Revision, credentialRevision: cr.Metadata.Revision,
			next: next,
		}
		earliest = earlierTime(earliest, next)
	}
	if !hasEligible {
		return s.Now().Add(EnlaceMACMaxAge)
	}
	return earliest
}

func earlierTime(current, candidate time.Time) time.Time {
	if candidate.IsZero() {
		return current
	}
	if current.IsZero() || candidate.Before(current) {
		return candidate
	}
	return current
}

func stoppedRadioRefresh(d Device, revision uint64) bool {
	a := d.LastAttempt
	return a != nil && a.DeviceRevision == d.Revision && a.CredentialRevision == revision &&
		(a.Code == RadioCodeRemoteAuthFailed || a.Code == TrustChanged)
}

func (s *Service) refreshDueAP(
	ctx context.Context, profile string, d Device, guard func() Code, report func(string, time.Duration, Code),
) time.Time {
	store, ok := s.Store.(RadioStore)
	if !ok {
		return time.Time{}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	release := s.reserveScheduledRegistration(d, cancel)
	if release == nil {
		return time.Time{}
	}
	defer release()
	// Check freshness after admission, so a just-finished Clientes read also counts.
	// ignored: the scheduler does not use UI preferences.
	r, _, code := store.RadioCurrent(ctx, profile, d.ID)
	if code != OK {
		return time.Time{}
	}
	started := s.Now()
	if at := recentScheduledRegistration(r, started); !at.IsZero() {
		return at.Add(EnlaceMACMaxAge).Add(time.Nanosecond)
	}
	// ignored: publication is verified by the returned code and the existing registration log.
	_, code = s.refreshAPRegistration(ctx, profile, d.ID, guard)
	finished := s.Now()
	report(d.ID, finished.Sub(started), code)
	return finished.Add(EnlaceMACMaxAge)
}

func recentScheduledRegistration(r *RadioReading, now time.Time) time.Time {
	if !equipment.IsAPRegistration(r) || !r.Compatible {
		return time.Time{}
	}
	at, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(r))
	if err != nil || !freshEnlaceMAC(at, now) {
		return time.Time{}
	}
	return at
}

func (s *Service) reserveScheduledRegistration(d Device, cancel context.CancelFunc) func() {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.prune()
	if s.Closed || s.radioJobCapacityLocked(0) != OK {
		return nil
	}
	for _, job := range s.Jobs {
		if !job.Released && jobUsesEndpoint(job, d) {
			return nil
		}
	}
	id, code := s.IDs.ID()
	if code != OK {
		return nil
	}
	s.Jobs[id] = &runningJob{Command: Command{Op: "radio.scheduled-registration"}, Device: d, Cancel: cancel,
		View: Job{ID: id, DeviceID: d.ID, State: "RUNNING", Code: OK}}
	s.WG.Add(1)
	return func() {
		s.Mu.Lock()
		delete(s.Jobs, id)
		s.Mu.Unlock()
		s.WG.Done()
	}
}
