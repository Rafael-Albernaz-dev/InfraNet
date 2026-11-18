package ipc

import (
	"context"
	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"time"
)

type inspectGoldenEntry struct {
	capture   *routerssh.RadioGoldenCapture
	createdAt time.Time
}

type InspectGoldenReport struct {
	Golden   string
	Captured bool
	Code     string
	Reason   string
}

func (s *Server) handleInspectRadioGoldenStart(
	ctx context.Context, uid uint32, q Request, owner string,
) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.equipment == nil || q.Inspect == nil {
		return r
	}
	scope := inspectScopeFromRequest(q, owner)
	if c := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code { return access.OK }); c != access.OK {
		r.Code = foundation.Code(c)
		return r
	}
	dev, code := s.findInspectDevice(ctx, uid, scope, q.Inspect.DeviceID)
	if code != equipment.OK {
		r.Code = foundation.Code(code)
		return r
	}
	st := s.ensureInspect()
	pruneExpiredGoldenCaptures(st)
	capture := routerssh.BeginRadioGolden(dev.ID)
	v, c := s.equipment.HandleRadio(ctx, equipment.Command{
		Op: "radio.start", UID: uid, Scope: scope,
	}, equipment.RadioInput{
		DeviceID:  dev.ID,
		Revision:  dev.Revision,
		Operation: uuid.NewString(),
		Mode:      equipment.RadioOnce,
		Family:    equipment.RadioStandalone,
	})
	if c != equipment.OK || v.Job == nil {
		capture.Close()
		r.Code = foundation.Code(c)
		return r
	}
	st.mu.Lock()
	st.goldenCaptures[v.Job.ID] = &inspectGoldenEntry{capture: capture, createdAt: time.Now()}
	st.mu.Unlock()
	return Response{
		Version: 1, RequestID: q.RequestID, Code: foundation.OK,
		Data: &Data{
			ContractRevision: ProductRevision, ProductVersion: ProductVersion,
			Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
			Authenticated: true,
			Inspect:       &InspectView{GoldenJobID: v.Job.ID},
		},
	}
}

func (s *Server) handleInspectRadioGoldenStatus(
	ctx context.Context, uid uint32, q Request, owner string,
) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.equipment == nil || q.Inspect == nil {
		return r
	}
	scope := inspectScopeFromRequest(q, owner)
	if c := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code { return access.OK }); c != access.OK {
		r.Code = foundation.Code(c)
		return r
	}
	v, c := s.equipment.HandleRadio(ctx, equipment.Command{
		Op: "radio.status", UID: uid, Scope: scope,
	}, equipment.RadioInput{JobID: q.Inspect.JobID})
	if c != equipment.OK || v.Job == nil {
		s.popGoldenCapture(q.Inspect.JobID).Close()
		r.Code = foundation.Code(c)
		return r
	}
	view := &InspectView{GoldenJobID: v.Job.ID}
	if v.Job.State != "RUNNING" {
		capture := s.popGoldenCapture(q.Inspect.JobID)
		defer capture.Close()
		golden, captured := capture.Result()
		// ignored: golden status view carries only the reason string.
		reason, _ := extractRadioFailureReason(&v, *v.Job)
		view.GoldenDone = true
		view.Golden = golden
		view.GoldenCaptured = captured
		view.GoldenCode = string(v.Job.Code)
		view.GoldenReason = reason
	}
	return Response{
		Version: 1, RequestID: q.RequestID, Code: foundation.OK,
		Data: &Data{
			ContractRevision: ProductRevision, ProductVersion: ProductVersion,
			Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
			Authenticated: true,
			Inspect:       view,
		},
	}
}

func inspectScopeFromRequest(q Request, owner string) access.Command {
	return access.Command{
		Owner: owner, Session: q.Session, Profile: q.Profile, Activation: q.Activation,
		ExpectedProfile: q.ExpectedProfile, ExpectedActivation: q.ExpectedActivation,
	}
}

func (s *Server) popGoldenCapture(jobID string) *routerssh.RadioGoldenCapture {
	st := s.ensureInspect()
	st.mu.Lock()
	defer st.mu.Unlock()
	entry := st.goldenCaptures[jobID]
	delete(st.goldenCaptures, jobID)
	if entry == nil {
		return nil
	}
	return entry.capture
}

func pruneExpiredGoldenCaptures(st *inspectState) {
	cutoff := time.Now().Add(-2 * time.Minute)
	st.mu.Lock()
	defer st.mu.Unlock()
	for id, entry := range st.goldenCaptures {
		if entry == nil || entry.createdAt.Before(cutoff) {
			if entry != nil {
				entry.capture.Close()
			}
			delete(st.goldenCaptures, id)
		}
	}
}

func (c *InspectClient) ReadRadioGolden(
	ctx context.Context, target string,
) (*InspectGoldenReport, foundation.Code) {
	// ignored: groups and error maps are not needed when resolving a device for golden capture.
	devs, _, _, code := c.listRawDevicesWithRetry(ctx, true)
	if code != foundation.OK {
		return nil, code
	}
	// ignored: CPE ordinal is not needed for golden capture.
	d, _, found := resolveInspectTargetDevice(devs, target)
	if !found {
		return nil, foundation.Invalid
	}
	startResp := c.authCall(ctx, Request{
		Op: "inspect.radio-golden-start", Inspect: &InspectInput{DeviceID: d.ID},
	})
	if startResp.Code != foundation.OK || startResp.Data == nil ||
		startResp.Data.Inspect == nil || startResp.Data.Inspect.GoldenJobID == "" {
		return nil, startResp.Code
	}
	return c.pollRadioGoldenJob(ctx, startResp.Data.Inspect.GoldenJobID)
}

func (c *InspectClient) pollRadioGoldenJob(
	ctx context.Context, jobID string,
) (*InspectGoldenReport, foundation.Code) {
	deadline := time.Now().Add(equipment.QueryBudget + 2*time.Second)
	for time.Now().Before(deadline) {
		r := c.authCall(ctx, Request{
			Op: "inspect.radio-golden-status", Inspect: &InspectInput{JobID: jobID},
		})
		if r.Code != foundation.OK || r.Data == nil || r.Data.Inspect == nil {
			return nil, r.Code
		}
		iv := r.Data.Inspect
		if iv.GoldenDone {
			return &InspectGoldenReport{
				Golden:   iv.Golden,
				Captured: iv.GoldenCaptured,
				Code:     iv.GoldenCode,
				Reason:   iv.GoldenReason,
			}, foundation.OK
		}
		time.Sleep(inspectPollInterval)
	}
	return nil, foundation.Deadline
}
