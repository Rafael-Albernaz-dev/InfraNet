package ipc

import (
	"context"
	"crypto/subtle"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
	"log"
	"strings"
	"time"
)

func (s *Server) resolveInspectOwner(q Request, peer string) string {
	if q.Session == "" {
		return peer
	}
	st := s.ensureInspect()
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[q.Session]
	if !ok || sess.machine != q.machineID {
		return peer
	}
	return sess.owner
}

func (s *Server) isOwnerAlive(owner string) bool {
	if strings.HasPrefix(owner, "collector:") {
		return s.collector != nil && s.collector.hasOwner(owner)
	}
	if !strings.HasPrefix(owner, "inspect:") {
		return ownerAlive(owner)
	}
	st := s.ensureInspect()
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, v := range st.sessions {
		if v.owner == owner {
			return true
		}
	}
	return false
}

func (s *Server) reapSessions() {
	if s.account != nil {
		s.account.Reap(s.isOwnerAlive)
	}
}

func (s *Server) reapSessionsFor(q Request) {
	if s.account != nil && (collectorPriority(q.Op) || collectorParallelRead(q.Op)) {
		s.account.TryReap(s.isOwnerAlive)
		return
	}
	s.reapSessions()
}

func (s *Server) finishInspectAudit(uid uint32, peer string, q Request, r Response) Response {
	st := s.ensureInspect()
	st.mu.Lock()
	s.captureAccountMetadataLocked(st, q, r)
	s.captureDeviceOutcomesLocked(st, q, r)
	tracked := isInspect(q.Op)
	if !tracked && q.Session != "" {
		// ignored: only session presence in the map is needed.
		_, tracked = st.sessions[q.Session]
	}
	if tracked && !(isInspectPoll(q.Op) && r.Code == foundation.OK) {
		at := time.Now().UTC().Format(time.RFC3339Nano)
		entry := InspectAuditEntry{UID: uid, Peer: peer, At: at, Op: q.Op, Code: r.Code, profile: q.Profile}
		if len(st.audit) >= 256 {
			st.audit = append(st.audit[1:], entry)
		} else {
			st.audit = append(st.audit, entry)
		}
		log.Printf("inspect audit uid=%d peer=%s at=%s op=%s code=%s", uid, peer, at, q.Op, r.Code)
	}
	st.mu.Unlock()
	return r
}

// isInspectPoll marks the job-status calls a read repeats while it waits; the
// audit keeps the call that started the read and any poll that failed.
func isInspectPoll(op string) bool {
	switch op {
	case "pppoe.collect-status", "pppoe.read-status", "radio.status", "config.list", "access.snapshot",
		"inspect.radio-golden-status", "inspect.probe-status":
		return true
	}
	return false
}

func (s *Server) captureAccountMetadataLocked(st *inspectState, q Request, r Response) {
	if r.Code != foundation.OK {
		return
	}
	if q.Op == "access.register" && q.Name != "" {
		st.accountName = q.Name
	}
	if r.Data != nil {
		if r.Data.Name != "" {
			st.accountName = r.Data.Name
		}
		if r.Data.Authenticated && r.Data.Activation != "" {
			st.currentActivation = r.Data.Activation
		}
		for _, c := range r.Data.Companies {
			st.companies[c.ID] = c.Name
		}
	}
	if q.Op == "access.logout" || q.Op == "access.recover" || q.Op == "access.reset-complete" {
		forgetInspectSessions(st, q.machineID)
	}
}

func forgetInspectSessions(st *inspectState, machine string) {
	if machine == "" {
		clear(st.sessions)
		return
	}
	for id, session := range st.sessions {
		if session.machine == machine {
			delete(st.sessions, id)
		}
	}
}

func (s *Server) captureDeviceOutcomesLocked(st *inspectState, q Request, r Response) {
	if r.Data == nil {
		return
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	if r.Data.Radio != nil && r.Data.Radio.Job != nil {
		j := r.Data.Radio.Job
		if j.DeviceID != "" && j.State == "FAILED" {
			// ignored: device error summary records only the reason string, not failure byte counts.
			reason, _ := extractRadioFailureReason(r.Data.Radio, *j)
			st.errors[inspectDeviceKey(q, j.DeviceID)] = InspectDeviceError{Code: string(j.Code), Reason: reason, At: at}
		} else if j.DeviceID != "" && j.State == "SUCCEEDED" {
			delete(st.errors, inspectDeviceKey(q, j.DeviceID))
		}
	}
	s.capturePPOutcomesLocked(st, q, r, at)
}

func (s *Server) capturePPOutcomesLocked(st *inspectState, q Request, r Response, at string) {
	if r.Data.PPPoE == nil || r.Data.PPPoE.Job == nil {
		return
	}
	j := r.Data.PPPoE.Job
	if j.DeviceID != "" && j.State == "FAILED" {
		reason := ""
		if j.PPPoE != nil {
			reason = j.PPPoE.Quality.Reason
		}
		st.errors[inspectDeviceKey(q, j.DeviceID)] = InspectDeviceError{Code: string(j.Code), Reason: reason, At: at}
	}
	if q.Op == "pppoe.read-status" && r.Data.PPPoE.Read != nil && j.DeviceID != "" {
		read := r.Data.PPPoE.Read
		// ignored: only existence of a previous sample is checked.
		if _, exists := st.firstSamples[inspectDeviceKey(q, j.DeviceID)]; !exists || read.Cost.Commands > 0 {
			src := "measured"
			if read.Cost.Commands == 0 {
				src = "seed"
			}
			ms := read.Duration / int64(time.Millisecond)
			st.firstSamples[inspectDeviceKey(q, j.DeviceID)] = InspectFirstSample{
				Scope: read.Scope, Source: src, ElapsedMS: ms, At: read.Ended,
			}
		}
	}
}

func (s *Server) dispatchInspect(ctx context.Context, uid uint32, q Request, peer string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.account == nil || q.Inspect == nil {
		return r
	}
	if subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		r.Code = foundation.Unauthenticated
		return r
	}
	if q.Op == "inspect.status" {
		return s.handleInspectStatus(ctx, uid, q)
	}
	s.reapSessions()
	switch q.Op {
	case "inspect.login":
		return s.handleInspectLogin(ctx, uid, q)
	case "inspect.resume":
		return s.handleInspectResume(ctx, uid, q)
	case "inspect.logout":
		return s.handleInspectLogout(q)
	case "inspect.conns":
		if q.machineID != "" {
			return s.collectorInspectConns(ctx, uid, q)
		}
		return s.handleInspectConns(ctx, q)
	case "inspect.events":
		return s.handleInspectEvents(ctx, uid, q, s.resolveInspectOwner(q, peer))
	case "inspect.log":
		return s.handleInspectLog(ctx, uid, q, s.resolveInspectOwner(q, peer))
	case collectorSmokeOp:
		return s.handleCollectorSmoke(ctx, uid, q)
	case "inspect.radio-golden-start":
		return s.handleInspectRadioGoldenStart(ctx, uid, q, s.resolveInspectOwner(q, peer))
	case "inspect.radio-golden-status":
		return s.handleInspectRadioGoldenStatus(ctx, uid, q, s.resolveInspectOwner(q, peer))
	default:
		return s.dispatchInspectDiagnostics(ctx, uid, q, s.resolveInspectOwner(q, peer))
	}
}

func (s *Server) handleInspectStatus(ctx context.Context, uid uint32, q Request) Response {
	s.account.TryReap(s.isOwnerAlive)
	if q.machineID != "" {
		return s.collectorInspectStatus(ctx, uid, q)
	}
	st := s.ensureInspect()
	companyID, companyName := s.activeCompanyInfo(ctx, st)
	vaultOK := s.equipment != nil && s.equipment.VaultAvailable()
	sess, activation, ok := s.lookupInspectSession(st, q.Session)

	auth := ok && s.inspectSessionUsable(ctx, uid, q.Session, sess.owner, companyID, activation)
	if auth {
		s.syncInspectSession(st, q.Session, companyID, activation)
	}
	errs, audit := s.inspectStatusSnapshot(st)
	status := &InspectStatus{
		Service:          "ready",
		Version:          ProductVersion,
		Instance:         s.identity.Instance,
		CompanyID:        companyID,
		CompanyName:      companyName,
		HeartbeatSeconds: int64(time.Since(s.started) / time.Second),
		VaultAvailable:   vaultOK,
		Authenticated:    auth,
	}
	respActivation := s.identity.Activation
	if auth {
		respActivation = activation
	}
	return Response{
		Version: 1, RequestID: q.RequestID, Code: foundation.OK,
		Data: &Data{
			ContractRevision: ProductRevision, ProductVersion: ProductVersion,
			Instance: s.identity.Instance, Profile: companyID, Activation: respActivation,
			Authenticated: auth, VaultAvailable: vaultOK,
			Inspect: &InspectView{Status: status, Errors: errs, Audit: audit},
		},
	}
}

func (s *Server) lookupInspectSession(st *inspectState, sessionID string) (inspectSession, string, bool) {
	if sessionID == "" {
		return inspectSession{}, "", false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	sess, ok := st.sessions[sessionID]
	if !ok {
		return inspectSession{}, "", false
	}
	if sess.machine != "" {
		return sess, sess.activation, true
	}
	activation := st.currentActivation
	if activation == "" {
		activation = sess.activation
	}
	if activation == "" {
		activation = s.identity.Activation
	}
	return sess, activation, true
}

func (s *Server) inspectSessionUsable(
	ctx context.Context, uid uint32, sessionID, owner, companyID, activation string,
) bool {
	if s.account == nil || sessionID == "" {
		return false
	}
	if companyID != "" {
		scope := access.Command{
			Owner: owner, Session: sessionID, Profile: companyID, Activation: activation,
			ExpectedProfile: companyID, ExpectedActivation: activation, ReadOnly: true,
		}
		return s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code { return access.OK }) == access.OK
	}
	// ignored: access.snapshot validation only checks the returned authorization code.
	_, code := s.account.Handle(ctx, uid, access.Command{
		Op: "access.snapshot", Owner: owner, Session: sessionID, Profile: "", Activation: activation,
	})
	return code == access.OK
}

func (s *Server) syncInspectSession(st *inspectState, sessionID, companyID, activation string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if sess, ok := st.sessions[sessionID]; ok {
		sess.profile = companyID
		sess.activation = activation
		st.sessions[sessionID] = sess
	}
}

func (s *Server) inspectStatusSnapshot(st *inspectState) (map[string]InspectDeviceError, []InspectAuditEntry) {
	st.mu.Lock()
	defer st.mu.Unlock()
	errs := make(map[string]InspectDeviceError, len(st.errors))
	for k, v := range st.errors {
		errs[k] = v
	}
	audit := append([]InspectAuditEntry(nil), st.audit...)
	return errs, audit
}

func (s *Server) activeCompanyInfo(ctx context.Context, st *inspectState) (string, string) {
	st.mu.Lock()
	hook := st.hooks.ActiveCompany
	st.mu.Unlock()
	if hook != nil {
		return hook(ctx)
	}
	if s.account == nil {
		return "", ""
	}
	id, ok := s.account.ActiveProfile(ctx)
	if !ok {
		return "", ""
	}
	st.mu.Lock()
	name := st.companies[id]
	st.mu.Unlock()
	return id, name
}

func (s *Server) resolveAccountName(ctx context.Context, st *inspectState) string {
	st.mu.Lock()
	hook := st.hooks.AccountName
	cached := st.accountName
	st.mu.Unlock()
	if hook != nil {
		if name := hook(ctx); name != "" {
			return name
		}
	}
	return cached
}

func (s *Server) handleInspectLogin(ctx context.Context, uid uint32, q Request) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Unauthenticated}
	st := s.ensureInspect()
	name := s.resolveAccountName(ctx, st)
	token, err := RandomID()
	if err != nil {
		r.Code = foundation.Unavailable
		return r
	}
	owner := "inspect:" + token
	v, c := s.account.Handle(ctx, uid, access.Command{
		Op: "access.login", Owner: owner, Name: name, Password: q.Inspect.Password, KeepGrants: true,
	})
	r.Code = foundation.Code(c)
	if c != access.OK {
		if c == access.Unauthorized && v.ErrorReason == access.WrongPasswordReason {
			r.ErrorDetail = &ErrorDetail{Reason: access.WrongPasswordReason}
		}
		return r
	}
	return s.storeInspectSession(st, q, owner, v)
}

func (s *Server) handleInspectResume(ctx context.Context, uid uint32, q Request) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Unauthenticated}
	st := s.ensureInspect()
	owner, err := inspectResumeOwner(q.machineID)
	if err != nil {
		r.Code = foundation.Unavailable
		return r
	}
	v, c := s.account.Handle(ctx, uid, access.Command{
		Op: "access.resume", Owner: owner, Grant: q.Inspect.Grant, MachineID: q.machineID,
	})
	if c == access.OK && q.machineID != "" && q.Profile != "" && q.Profile != v.Profile {
		v, c = s.selectInspectCollectorCompany(ctx, uid, q, owner, v)
	}
	r.Code = foundation.Code(c)
	if c != access.OK {
		return r
	}
	return s.storeInspectSession(st, q, owner, v)
}

func (s *Server) selectInspectCollectorCompany(
	ctx context.Context, uid uint32, q Request, owner string, current access.View,
) (access.View, access.Code) {
	return s.account.Handle(ctx, uid, access.Command{
		Op: "company.select", Owner: owner, MachineID: q.machineID, Session: current.Session,
		Profile: current.Profile, Activation: current.Activation, Name: q.Profile,
	})
}

func inspectResumeOwner(machine string) (string, error) {
	if machine != "" {
		return "inspect:collector:" + machine, nil
	}
	token, err := RandomID()
	return "inspect:" + token, err
}

func (s *Server) storeInspectSession(st *inspectState, q Request, owner string, v access.View) Response {
	st.mu.Lock()
	if v.Name != "" {
		st.accountName = v.Name
	}
	for _, c := range v.Companies {
		st.companies[c.ID] = c.Name
	}
	if v.Activation != "" && q.machineID == "" {
		st.currentActivation = v.Activation
	}
	st.sessions[v.Session] = inspectSession{
		owner: owner, machine: q.machineID, profile: v.Profile, activation: v.Activation,
	}
	st.mu.Unlock()
	d := accessData(v, s.identity.Instance, int64(time.Since(s.started)/time.Second))
	d.Grant = ""
	d.Expires = ""
	return Response{Version: 1, RequestID: q.RequestID, Code: foundation.OK, Data: d}
}

func (s *Server) handleInspectLogout(q Request) Response {
	st := s.ensureInspect()
	st.mu.Lock()
	delete(st.sessions, q.Session)
	st.mu.Unlock()
	s.reapSessions()
	return Response{
		Version: 1, RequestID: q.RequestID, Code: foundation.OK,
		Data: &Data{
			ContractRevision: ProductRevision, ProductVersion: ProductVersion,
			Instance: s.identity.Instance, Inspect: &InspectView{},
		},
	}
}

func (s *Server) handleInspectConns(ctx context.Context, q Request) Response {
	st := s.ensureInspect()
	st.mu.Lock()
	hook := st.hooks.Conns
	samples := make(map[string]InspectFirstSample, len(st.firstSamples))
	for k, v := range st.firstSamples {
		samples[k] = v
	}
	errs := make(map[string]InspectDeviceError, len(st.errors))
	for k, v := range st.errors {
		errs[k] = v
	}
	st.mu.Unlock()
	conns := []InspectConn{}
	if hook != nil {
		conns = hook()
	}
	for i := range conns {
		if conns[i].FirstSample == nil {
			if sm, ok := samples[conns[i].DeviceID]; ok {
				cp := sm
				conns[i].FirstSample = &cp
			}
		}
	}
	return Response{
		Version: 1, RequestID: q.RequestID, Code: foundation.OK,
		Data: &Data{
			ContractRevision: ProductRevision, ProductVersion: ProductVersion,
			Instance: s.identity.Instance,
			Inspect:  &InspectView{Conns: conns, Errors: errs},
		},
	}
}
