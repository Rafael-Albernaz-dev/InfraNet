package ipc

import (
	"context"
	"slices"
	"strings"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

func inspectDeviceKey(q Request, id string) string {
	if q.machineID == "" {
		return id
	}
	return q.Profile + "\x00" + id
}

func (s *Server) collectorInspectSession(ctx context.Context, uid uint32, q Request, st *inspectState) (inspectSession, bool) {
	// ignored: the collector session carries its own activation.
	sess, _, ok := s.lookupInspectSession(st, q.Session)
	if !ok || sess.machine != q.machineID {
		return inspectSession{}, false
	}
	if !s.inspectSessionUsable(ctx, uid, q.Session, sess.owner, sess.profile, sess.activation) {
		return inspectSession{}, false
	}
	return sess, true
}

func (s *Server) collectorInspectStatus(ctx context.Context, uid uint32, q Request) Response {
	st := s.ensureInspect()
	status := &InspectStatus{Service: "ready", Version: ProductVersion,
		HeartbeatSeconds: int64(time.Since(s.started) / time.Second)}
	data := &Data{ContractRevision: ProductRevision, ProductVersion: ProductVersion, Inspect: &InspectView{Status: status}}
	if sess, ok := s.collectorInspectSession(ctx, uid, q, st); ok {
		scope := s.collectorInspectSnapshot(st, sess.profile)
		status.CompanyID, status.CompanyName = sess.profile, scope.name
		status.Instance, status.Authenticated = s.identity.Instance, true
		status.VaultAvailable = s.equipment != nil && s.equipment.VaultAvailable()
		data.Instance, data.Profile, data.Activation = s.identity.Instance, sess.profile, sess.activation
		data.Authenticated, data.VaultAvailable = true, status.VaultAvailable
		data.Inspect.Errors, data.Inspect.Audit = scope.errors, scope.audit
	}
	return Response{Version: 1, RequestID: q.RequestID, Code: foundation.OK, Data: data}
}

type collectorInspectData struct {
	name    string
	errors  map[string]InspectDeviceError
	samples map[string]InspectFirstSample
	audit   []InspectAuditEntry
	conns   func() []InspectConn
}

func (s *Server) collectorInspectSnapshot(st *inspectState, company string) collectorInspectData {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := collectorInspectData{name: st.companies[company], conns: st.hooks.Conns}
	if company == "" {
		return out
	}
	prefix := company + "\x00"
	out.errors, out.samples = companyInspectEntries(st.errors, prefix), companyInspectEntries(st.firstSamples, prefix)
	for _, entry := range st.audit {
		if entry.profile == company {
			out.audit = append(out.audit, entry)
		}
	}
	return out
}

func companyInspectEntries[T any](source map[string]T, prefix string) map[string]T {
	scoped := make(map[string]T)
	for key, value := range source {
		if id, ok := strings.CutPrefix(key, prefix); ok {
			scoped[id] = value
		}
	}
	return scoped
}

func (s *Server) collectorInspectConns(ctx context.Context, uid uint32, q Request) Response {
	st := s.ensureInspect()
	sess, ok := s.collectorInspectSession(ctx, uid, q, st)
	if !ok || sess.profile == "" || s.collectorTransfer == nil {
		return inspectError(q, foundation.Unauthenticated)
	}
	ids, err := s.collectorTransfer.store.CollectorDeviceIDs(ctx, sess.profile)
	if err != nil {
		return inspectError(q, foundation.Unavailable)
	}
	scope := s.collectorInspectSnapshot(st, sess.profile)
	conns := []InspectConn{}
	if scope.conns != nil {
		conns = slices.DeleteFunc(slices.Clone(scope.conns()), func(conn InspectConn) bool {
			return !ids[conn.DeviceID]
		})
	}
	for i, conn := range conns {
		if sample, found := scope.samples[conn.DeviceID]; found && conn.FirstSample == nil {
			conns[i].FirstSample = &sample
		}
	}
	// ignored: the second check only verifies that the session still has access.
	if _, ok := s.collectorInspectSession(ctx, uid, q, st); !ok {
		return inspectError(q, foundation.Unauthenticated)
	}
	q.Profile, q.Activation = sess.profile, sess.activation
	return s.inspectResponse(q, &InspectView{Conns: conns, Errors: scope.errors})
}

func (s *Server) finishInspectDiagnostics(
	ctx context.Context, uid uint32, q Request, scope access.Command, view *InspectView,
) Response {
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	return s.inspectResponse(q, view)
}
