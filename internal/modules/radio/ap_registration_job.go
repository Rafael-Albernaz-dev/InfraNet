package radio

import (
	"context"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func (s *Service) startAPRegistration(ctx context.Context, q Command, in RadioInput) (*Job, Code) {
	if !access.ValidCompanyID(in.Operation) || !access.ValidCompanyID(in.DeviceID) || in.RowID != "" || in.Bind != nil {
		return nil, Invalid
	}
	state, code := s.Store.ReadEquipment(ctx, q.Scope.Profile)
	if code != OK {
		return nil, code
	}
	d := device(&state, in.DeviceID)
	if !validEnlaceAP(d) || d.Fingerprint == "" {
		return nil, TrustRequired
	}
	q.Operation = in.Operation
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.prune()
	if s.Closed {
		return nil, Unavailable
	}
	plan := radioStartPlan{input: in, devices: []Device{*d}}
	if job, code := s.existingRadioJobLocked(q, plan); job != nil || code != OK {
		return job, code
	}
	previous := s.completedRadioRefreshLocked(q, d.ID, in.Mode)
	if s.radioJobCapacityLocked(len(previous)) != OK {
		return nil, access.Busy
	}
	id, code := s.IDs.ID()
	if code != OK {
		return nil, code
	}
	jobCtx, cancel := context.WithTimeout(context.Background(), QueryBudget)
	job := &runningJob{Command: q, RadioInput: in, Device: *d, Cancel: cancel,
		View: Job{ID: id, DeviceID: in.DeviceID, Kind: q.Op, State: "RUNNING", Code: OK}}
	// Keep the last result queryable until a successor has been admitted.
	for _, previousID := range previous {
		delete(s.Jobs, previousID)
	}
	s.Jobs[id] = job
	s.WG.Add(1)
	go s.runAPRegistration(jobCtx, job)
	return copyJob(job), OK
}

func (s *Service) completedRadioRefreshLocked(q Command, deviceID string, mode RadioMode) []string {
	var ids []string
	for id, job := range s.Jobs {
		if job.Released && job.RadioInput.Mode == mode &&
			job.Device.ID == deviceID && sameScope(q, job.Command) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *Service) runAPRegistration(ctx context.Context, job *runningJob) {
	defer s.WG.Done()
	defer job.Cancel()
	guard := func() Code {
		return s.authorized(ctx, job.Command, func(uint64) Code { return OK })
	}
	r, code := s.refreshOpenAPRegistration(ctx, job.Command.Scope.Profile, job.Device, guard)
	switch code {
	case OK:
		s.publishOnceRadioView(job, equipment.RadioView{Reading: r, APCode: OK})
	case equipment.APRegistrationStationMode:
		s.publishOnceRadioView(job, equipment.RadioView{APCode: code})
		code = OK
	}
	s.finishOnceRadioJob(ctx, job, code, nil)
}
