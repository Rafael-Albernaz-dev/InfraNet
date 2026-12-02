package access

import (
	"context"
	"time"
)

func (s *Service) Handle(ctx context.Context, uid uint32, q Command) (View, Code) {
	if uid != s.uid {
		return View{}, Unauthorized
	}
	v, c := s.dispatchHandle(ctx, uid, q)
	if c == OK && !isReadOnlyAccessOp(q.Op) {
		s.notifyInvalidation()
	}
	return v, c
}

func (s *Service) dispatchHandle(ctx context.Context, uid uint32, q Command) (View, Code) {
	switch q.Op {
	case "access.reset-begin":
		return s.resetBegin(ctx, q)
	case "access.reset-complete":
		return s.resetComplete(ctx, q)
	case "access.bootstrap":
		return s.handleBootstrap(ctx)
	case "access.register", "access.login", "access.recover":
		return s.handleCredentials(ctx, uid, q)
	case "access.check-issued", "access.ack-issued":
		return s.handleIssuedRecovery(ctx, q)
	case "access.change-password", "access.finish-provisional":
		return s.changePassword(ctx, uid, q)
	case "access.renew-recovery":
		return s.renewRecovery(ctx, uid, q)
	case CollectorForgetMachine:
		return s.forgetCollectorMachine(ctx, q)
	case "access.resume":
		return s.handleResume(ctx, uid, q)
	case "access.invite-redeem":
		return s.redeemInvitation(ctx, uid, q)
	default:
		return s.handleAuthenticated(ctx, uid, q)
	}
}
func (s *Service) handleBootstrap(ctx context.Context) (View, Code) {
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	return View{Setup: st.Account == nil, Theme: "light", Companies: []Company{}}, OK
}
func (s *Service) issueOpenTokens(remember bool) (string, string, Code) {
	id, c := s.crypto.Token()
	if c != OK {
		return "", "", c
	}
	grant := ""
	if remember {
		grant, c = s.crypto.Token()
		if c != OK {
			return "", "", c
		}
	}
	return id, grant, OK
}

// grantPolicy says what a successful login does with remembered grants.
type grantPolicy int

const (
	forgetGrants  grantPolicy = iota // login without "remember me": forget all grants
	rememberGrant                    // add a grant for this client
	keepGrants                       // session only: leave other clients' grants alone
)

func loginGrantPolicy(q Command) grantPolicy {
	switch {
	case q.KeepGrants:
		return keepGrants
	case q.Remember:
		return rememberGrant
	default:
		return forgetGrants
	}
}

type openGrant struct {
	policy          grantPolicy
	secret, machine string
}

func (s *Service) commitOpenSession(st *State, grant openGrant, verified User, out *State) Code {
	current := st.principal(verified.ID)
	if !current.active() || !current.acceptsPasswordAt(s.now()) || current.Epoch != verified.Epoch ||
		!st.admitsMachine(verified.ID, grant.machine) ||
		!s.crypto.Equal(current.Password.Hash, verified.Password.Hash) ||
		!s.crypto.Equal(current.Password.Salt, verified.Password.Salt) {
		return Unauthorized
	}
	st.Failures = 0
	st.NextAttempt = time.Time{}
	st.removeExpiredGrants(s.now())
	switch grant.policy {
	case forgetGrants:
		st.removeGrants(verified.ID, grant.machine)
	case rememberGrant:
		if grant.machine != "" {
			st.removeGrants(verified.ID, grant.machine)
		}
		if len(st.Grants) >= 32 {
			return Busy
		}
		st.Grants = append(
			st.Grants,
			Grant{Digest: s.crypto.Digest(grant.secret), Epoch: current.Epoch, User: current.ID,
				Machine: grant.machine, Expires: s.collectorGrantExpiry(grant.machine)},
		)
	case keepGrants:
		// Session-only login (infranet-inspect): the GUI's remembered login survives.
	}
	*out = *st
	return OK
}

func (st *State) removeExpiredGrants(now time.Time) {
	live := make([]Grant, 0, len(st.Grants))
	for _, g := range st.Grants {
		if grantValidAt(now, g) && g.Epoch == st.principal(g.User).Epoch && st.admitsMachine(g.User, g.Machine) {
			live = append(live, g)
		}
	}
	st.Grants = live
}

func (s *Service) handleCredentials(ctx context.Context, uid uint32, q Command) (View, Code) {
	if c := admitCredentialInput(q); c != OK {
		return View{}, c
	}
	kdf := s.kdf
	if q.MachineID != "" {
		kdf = s.collectorKDF
		if c := s.collectorAttempts.reserve(s.now(), q); c != OK {
			return View{}, c
		}
	}
	select {
	case kdf <- struct{}{}:
		defer func() { <-kdf }()
	default:
		return View{}, Busy
	}
	if q.MachineID == "" {
		if c := s.reserve(ctx); c != OK {
			return View{}, c
		}
	}
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	if q.Op == "access.login" {
		return s.handleLogin(ctx, uid, q, st)
	}
	return s.handleRegisterOrRecover(ctx, q, st)
}

func (s *Service) handleLogin(ctx context.Context, uid uint32, q Command, st State) (View, Code) {
	if st.Account == nil {
		return View{}, Unauthorized
	}
	user := st.loginPrincipal(q.Name)
	verifier := st.Account.Password
	if user.active() {
		verifier = user.Password
	}
	valid := s.crypto.Verify(q.Password, verifier)
	if !valid || !user.active() || !user.acceptsPasswordAt(s.now()) || !st.admitsMachine(user.ID, q.MachineID) {
		return View{}, Unauthorized
	}
	return s.open(ctx, uid, q, loginGrantPolicy(q), user)
}

func (s *Service) validRecoveryRequest(q Command, st State) bool {
	if st.Account == nil || q.Name != st.Account.Name {
		return false
	}
	return s.crypto.Equal(s.crypto.Digest(q.Recovery), st.Account.Recovery)
}

func (s *Service) handleRegisterOrRecover(ctx context.Context, q Command, st State) (View, Code) {
	if q.Op == "access.register" && st.Account != nil {
		return View{}, Conflict
	}
	if q.Op == "access.recover" && !s.validRecoveryRequest(q, st) {
		return View{}, Unauthorized
	}
	password, c := s.crypto.Hash(q.Password)
	if c != OK {
		return View{}, c
	}
	recovery, c := s.crypto.Token()
	if c != OK {
		return View{}, c
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c = s.store.Update(ctx, func(current *State) Code {
		return s.applyRegisterOrRecover(current, st, q, password, recovery)
	})
	if c != OK {
		return View{}, c
	}
	s.sessions = map[string]session{}
	s.pendingRecovery = map[string]bool{}
	s.issued = map[string][]byte{q.Owner: s.crypto.Digest(recovery)}
	return View{Recovery: recovery, Theme: "light", Companies: []Company{}}, OK
}

func (s *Service) applyRegisterOrRecover(
	current *State, st State, q Command, password Verifier, recovery string,
) Code {
	if q.Op == "access.register" {
		if current.Account != nil {
			return Conflict
		}
		current.Account = &Account{Name: q.Name, Epoch: 1, Theme: "light"}
	}
	if q.Op == "access.recover" {
		if current.Account == nil || current.Account.Epoch != st.Account.Epoch ||
			!s.crypto.Equal(s.crypto.Digest(q.Recovery), current.Account.Recovery) {
			return Unauthorized
		}
		current.Account.Epoch++
	}
	current.Account.Password = password
	current.Account.Recovery = s.crypto.Digest(recovery)
	current.Grants = nil
	current.Failures = 0
	current.NextAttempt = time.Time{}
	return OK
}

func (s *Service) handleIssuedRecovery(ctx context.Context, q Command) (View, Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	digest, ok := s.issued[q.Owner]
	if !ok || st.Account == nil || !s.crypto.Equal(digest, st.Account.Recovery) ||
		len(q.Recovery) != 64 || !s.crypto.Equal(s.crypto.Digest(q.Recovery), digest) {
		return View{}, Unauthorized
	}
	if q.Op == "access.ack-issued" {
		delete(s.issued, q.Owner)
	}
	return View{Theme: "light", Companies: []Company{}}, OK
}

func (s *Service) handleResume(ctx context.Context, uid uint32, q Command) (View, Code) {
	if len(q.Grant) != 64 {
		return View{}, Unauthorized
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	if st.Account == nil {
		return View{}, Unauthorized
	}
	user := s.resumePrincipal(st, q)
	if !user.active() || user.MustChangePassword {
		return View{}, Unauthorized
	}
	s.pruneExpiredSessions()
	if len(s.sessions) >= 32 && s.ownerSession(q.Owner) == "" {
		return View{}, Busy
	}
	id, c := s.crypto.Token()
	if c != OK {
		return View{}, c
	}
	return s.installSession(st, uid, q, user, id), OK
}

func (s *Service) resumePrincipal(st State, q Command) User {
	digest := s.crypto.Digest(q.Grant)
	for _, g := range st.Grants {
		if !grantValidAt(s.now(), g) || g.Machine != q.MachineID || !s.crypto.Equal(digest, g.Digest) || !st.admitsMachine(g.User, g.Machine) {
			continue
		}
		if user := st.principal(g.User); user.Epoch == g.Epoch {
			return user
		}
	}
	return User{}
}

func (s *Service) pruneExpiredSessions() {
	for k, v := range s.sessions {
		if expired(s.now(), v.Expires) {
			delete(s.sessions, k)
		}
	}
}

func (s *Service) handleAuthenticated(ctx context.Context, uid uint32, q Command) (View, Code) {
	switch q.Op {
	case "access.snapshot", "company.brand-get", "access.collector-users":
		return s.readAuthenticated(ctx, uid, q)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	if c = s.authorized(st, uid, q); c != OK {
		return View{}, c
	}
	if q.Op == "company.brand-set" {
		return s.brand(ctx, st, q)
	}
	if s.blockedByPendingRecovery(q.Op) {
		return View{}, Busy
	}
	if isCollectorAccountAction(q.Op) {
		if st.principal(s.sessions[q.Session].User).Role != RoleAdmin {
			return View{}, Unauthorized
		}
		return s.collectorAccountAction(ctx, uid, q)
	}
	if q.Op == "access.logout" && (len(st.Users) > 0 || q.MachineID != "") {
		return s.logoutCollectorUser(ctx, q)
	}
	if q.Op == "company.select" && s.sessions[q.Session].Machine != "" {
		return s.selectCollectorCompany(st, q)
	}
	return s.mutateAuthenticatedState(ctx, uid, q, st)
}

func (s *Service) readAuthenticated(ctx context.Context, uid uint32, q Command) (View, Code) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, code := s.store.Read(ctx)
	if code != OK {
		return View{}, code
	}
	if code = s.authorized(st, uid, q); code != OK {
		return View{}, code
	}
	switch q.Op {
	case "company.brand-get":
		return s.brand(ctx, st, q)
	case "access.collector-users":
		return s.collectorUsers(st, q)
	default:
		v := s.sessionView(st, q.Session)
		v.Authenticated = true
		return v, OK
	}
}

func (s *Service) blockedByPendingRecovery(op string) bool {
	if len(s.pendingRecovery) == 0 {
		return false
	}
	return op == "company.select" || op == "company.create" || op == "access.logout"
}

func (s *Service) mutateAuthenticatedState(
	ctx context.Context, uid uint32, q Command, st State,
) (View, Code) {
	id, activation, c := s.prepareAuthenticatedMutation(q)
	if c != OK {
		return View{}, c
	}
	c = s.store.Update(ctx, func(current *State) Code {
		if code := s.authorized(*current, uid, q); code != OK {
			return code
		}
		if q.Op == "company.create" && current.principal(s.sessions[q.Session].User).Role != RoleAdmin {
			return Unauthorized
		}
		code := applyAuthenticatedOp(current, q, id)
		if code == OK {
			st = *current
		}
		return code
	})
	if c != OK {
		return View{}, c
	}
	if q.Op == "access.logout" {
		s.sessions = map[string]session{}
		s.pendingRecovery = map[string]bool{}
		return View{Theme: "light", Companies: []Company{}}, OK
	}
	if q.Op == "access.ack-recovery" {
		delete(s.pendingRecovery, q.Session)
	}
	s.activation = activation
	v := s.sessionView(st, q.Session)
	v.Authenticated = true
	return v, OK
}

func (s *Service) prepareAuthenticatedMutation(q Command) (string, string, Code) {
	id := ""
	if q.Op == "company.create" {
		if !ValidName(q.Name) || !ValidCompanyID(q.Operation) {
			return "", "", Invalid
		}
		id = q.Operation
	}
	activation := s.activation
	if q.Op == "company.select" {
		var c Code
		activation, c = s.crypto.Token()
		if c != OK {
			return "", "", c
		}
	}
	return id, activation, OK
}

func applyAuthenticatedOp(current *State, q Command, id string) Code {
	switch q.Op {
	case "access.ack-recovery":
		return OK
	case "access.logout":
		current.Account.Epoch++
		current.Grants = nil
		return OK
	case "company.create":
		return applyCompanyCreate(current, id, q.Name)
	case "company.select":
		return applyCompanySelect(current, q.Name)
	case "preferences.theme":
		if q.Theme != "light" && q.Theme != "dark" {
			return Invalid
		}
		current.Account.Theme = q.Theme
		return OK
	case "preferences.columns":
		return applyInventoryColumns(current, q)
	default:
		return Invalid
	}
}

func applyCompanyCreate(current *State, id, name string) Code {
	for _, existing := range current.Companies {
		if existing.ID == id {
			if existing.Name != name {
				return Invalid
			}
			return OK
		}
	}
	if len(current.Companies) >= 100 {
		return Invalid
	}
	current.Companies = append(current.Companies, Company{id, name})
	return OK
}

func applyCompanySelect(current *State, companyID string) Code {
	for _, v := range current.Companies {
		if v.ID == companyID {
			current.Account.Profile = companyID
			return OK
		}
	}
	return Invalid
}

func (s *Service) selectCollectorCompany(st State, q Command) (View, Code) {
	for _, company := range st.Companies {
		if company.ID != q.Name {
			continue
		}
		activation, code := s.crypto.Token()
		if code != OK {
			return View{}, code
		}
		current := s.sessions[q.Session]
		current.Profile, current.Activation = company.ID, activation
		s.sessions[q.Session] = current
		v := s.sessionView(st, q.Session)
		v.Authenticated = true
		return v, OK
	}
	return View{}, Invalid
}
