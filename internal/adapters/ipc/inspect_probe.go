package ipc

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type InspectProbeStore interface {
	ReadPPTarget(context.Context, string, string, bool) (equipment.PPTarget, equipment.Code)
}

type inspectProbeJob struct {
	owner, session, profile, activation string
	created                             time.Time
	result                              *routerssh.ProbeResult
}

type inspectProbeTask func(context.Context)

func attachInspectProbe(s *Server, st *inspectState) {
	for range 4 {
		s.StartBackground(func(ctx context.Context) {
			for {
				select {
				case <-ctx.Done():
					return
				case task := <-st.probeTasks:
					task(ctx)
				}
			}
		})
	}
}

func (s *Server) inspectProbeStart(ctx context.Context, uid uint32, q Request, owner string) Response {
	scope := inspectScopeFromRequest(q, owner)
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	st := s.ensureInspect()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.hooks.ProbeStore == nil || st.hooks.ProbeVault == nil || st.hooks.Registry == nil {
		return inspectError(q, foundation.Unavailable)
	}
	if q.Op == "inspect.probe-start" && !routerssh.IsInspectProbe(q.Inspect.Probe) {
		return s.inspectResponse(q, &InspectView{Probes: routerssh.InspectProbeNames()})
	}
	id := uuid.NewString()
	if !st.addInspectProbe(id, scope) {
		return inspectError(q, foundation.Busy)
	}
	hooks := st.hooks
	select {
	case st.probeTasks <- func(bg context.Context) { s.runInspectProbe(bg, uid, q, id, hooks) }:
		return s.inspectResponse(q, &InspectView{ProbeJobID: id})
	default:
		delete(st.probeJobs, id)
		return inspectError(q, foundation.Busy)
	}
}

func (st *inspectState) addInspectProbe(id string, scope access.Command) bool {
	now := time.Now()
	for key, job := range st.probeJobs {
		if now.Sub(job.created) > time.Minute {
			delete(st.probeJobs, key)
		}
	}
	if len(st.probeJobs) >= 64 {
		return false
	}
	st.probeJobs[id] = inspectProbeJob{owner: scope.Owner, session: scope.Session, profile: scope.Profile,
		activation: scope.Activation, created: now}
	return true
}

func (s *Server) runInspectProbe(parent context.Context, uid uint32, q Request, id string, hooks InspectHooks) {
	st := s.ensureInspect()
	st.mu.Lock()
	job, exists := st.probeJobs[id]
	st.mu.Unlock()
	if !exists {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 22*time.Second)
	defer cancel()
	scope := inspectScopeFromRequest(q, job.owner)
	result := s.runInspectOperation(ctx, uid, q, scope, hooks, job.created)
	st.mu.Lock()
	defer st.mu.Unlock()
	// ignored: presence is enough to ensure the job has not been pruned.
	if _, stillPresent := st.probeJobs[id]; stillPresent {
		job.result = &result
		st.probeJobs[id] = job
	}
}

func (s *Server) probeTarget(ctx context.Context, uid uint32, in *InspectInput, scope access.Command,
	hooks InspectHooks,
) routerssh.ProbeResult {
	target, code := hooks.ProbeStore.ReadPPTarget(ctx, scope.Profile, in.DeviceID, true)
	if code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	if code = validateProbeTarget(target); code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	check := func() equipment.Code {
		if auth := s.authorizeInspect(ctx, uid, scope); auth != foundation.OK {
			return equipment.Code(auth)
		}
		current, c := hooks.ProbeStore.ReadPPTarget(ctx, scope.Profile, in.DeviceID, false)
		if c == equipment.OK && !sameProbeTarget(target, current) {
			return equipment.Revision
		}
		return c
	}
	if code = check(); code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	meta := target.Credential.Metadata
	secret, code := hooks.ProbeVault.Open(target.Installation, target.Company, meta.ID, meta.Revision,
		target.Credential.Envelope, target.Wrapped)
	if code != equipment.OK {
		return routerssh.ProbeResult{Code: code}
	}
	defer func() { secret = "" }()
	result := hooks.Registry.InspectProbe(ctx, target, secret, in.Probe, check)
	if ctx.Err() == nil {
		if code = check(); code != equipment.OK {
			return routerssh.ProbeResult{Code: code}
		}
	}
	return result
}

func validateProbeTarget(target equipment.PPTarget) equipment.Code {
	switch {
	case !equipment.CollectionActive(target.Device):
		return equipment.Inactive
	case target.Device.Transport != equipment.TransportSSH:
		return equipment.Invalid
	case target.Device.Fingerprint == "":
		return equipment.TrustRequired
	default:
		return equipment.OK
	}
}

func sameProbeTarget(a, b equipment.PPTarget) bool {
	return a.Installation == b.Installation && a.Company == b.Company &&
		a.Device.Revision == b.Device.Revision && a.Credential.Metadata.ID == b.Credential.Metadata.ID &&
		a.Credential.Metadata.Revision == b.Credential.Metadata.Revision && slices.Equal(a.Wrapped, b.Wrapped)
}

func (s *Server) inspectProbeStatus(ctx context.Context, uid uint32, q Request, owner string) Response {
	scope := inspectScopeFromRequest(q, owner)
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	st := s.ensureInspect()
	st.mu.Lock()
	defer st.mu.Unlock()
	id := q.Inspect.JobID
	job, ok := st.probeJobs[id]
	if !ok || job.owner != owner || job.session != q.Session || job.profile != q.Profile || job.activation != q.Activation {
		return inspectError(q, foundation.Invalid)
	}
	if job.result != nil {
		delete(st.probeJobs, id)
	}
	return s.inspectResponse(q, &InspectView{ProbeJobID: id, ProbeResult: job.result})
}

func (s *Server) authorizeInspect(ctx context.Context, uid uint32, scope access.Command) foundation.Code {
	st := s.ensureInspect()
	// ignored: WithAuthorization validates the current activation against the request scope.
	sess, _, ok := s.lookupInspectSession(st, scope.Session)
	if !ok || sess.owner != scope.Owner {
		return foundation.Unauthenticated
	}
	return foundation.Code(s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code { return access.OK }))
}

func (s *Server) inspectResponse(q Request, view *InspectView) Response {
	return Response{Version: 1, RequestID: q.RequestID, Code: foundation.OK, Data: &Data{
		ContractRevision: ProductRevision, ProductVersion: ProductVersion, Instance: s.identity.Instance,
		Profile: q.Profile, Activation: q.Activation, Authenticated: true, Inspect: view,
	}}
}

func inspectError(q Request, code foundation.Code) Response {
	return Response{Version: 1, RequestID: q.RequestID, Code: code}
}
