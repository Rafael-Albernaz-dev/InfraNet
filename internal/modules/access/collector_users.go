package access

import (
	"context"
	"time"
)

type Role string

const (
	RoleAdmin      Role = "admin"
	RoleTechnician Role = "technician"
)

const (
	inviteTTL              = 24 * time.Hour
	provisionalPasswordTTL = 24 * time.Hour
	provisionalSessionTTL  = 5 * time.Minute
)

type User struct {
	ID, Name           string
	Role               Role
	Password           Verifier
	Epoch              uint64
	Disabled           bool
	MustChangePassword bool
	ProvisionalUntil   time.Time
	NeedsMachineInvite bool
	InviteDigest       []byte
	InviteKey          string
	InviteUntil        time.Time
	LastAccess         time.Time
}

type Machine struct {
	ID, User, Name, Key      string
	RegisteredAt, LastAccess time.Time
}

type Invitation struct {
	ID, Key string
	Expires time.Time
}

func (s *Service) ActiveInvitations(ctx context.Context) ([]Invitation, Code) {
	st, c := s.store.Read(ctx)
	if c != OK {
		return nil, c
	}
	return st.activeInvitations(s.now()), OK
}

func (st State) activeInvitations(now time.Time) []Invitation {
	var invitations []Invitation
	for _, u := range st.Users {
		if !u.Disabled && u.InviteKey != "" && now.Before(u.InviteUntil) {
			invitations = append(invitations, Invitation{ID: u.ID, Key: u.InviteKey, Expires: u.InviteUntil})
		}
	}
	return invitations
}

type UserSummary struct {
	Name               string
	Role               Role
	Disabled           bool
	InviteUntil        time.Time
	LastAccess         time.Time
	MachineCount       int
	NeedsMachineInvite bool
}

type MachineSummary struct {
	ID, Name, User           string
	RegisteredAt, LastAccess time.Time
	UserDisabled             bool
	Current                  bool
}

func (u User) active() bool {
	return u.Epoch != 0 && !u.Disabled
}

func (u User) acceptsPasswordAt(now time.Time) bool {
	return !u.MustChangePassword || now.Before(u.ProvisionalUntil)
}

func (st State) principal(id string) User {
	if id == "" {
		if st.Account == nil {
			return User{}
		}
		a := st.Account
		return User{Name: a.Name, Role: RoleAdmin, Password: a.Password, Epoch: a.Epoch}
	}
	for _, u := range st.Users {
		if u.ID == id {
			return u
		}
	}
	return User{}
}

func (st State) userIndex(name string) int {
	return userIndex(st.Users, name)
}

func (st *State) setPrincipalPassword(u User, pw Verifier) {
	if u.ID == "" {
		st.Account.Password = pw
		return
	}
	i := st.userIndex(u.Name)
	st.Users = append([]User(nil), st.Users...)
	st.Users[i].Password = pw
	if u.MustChangePassword {
		st.Users[i].MustChangePassword = false
		st.Users[i].ProvisionalUntil = time.Time{}
		st.Users[i].Epoch++
		st.removeGrants(u.ID, "")
	}
}

func (st State) loginPrincipal(name string) User {
	if u := st.principal(""); u.Name == name {
		return u
	}
	if i := st.userIndex(name); i >= 0 {
		return st.Users[i]
	}
	return User{}
}

func (st State) admitsMachine(user, id string) bool {
	// Local clients use the transport-authenticated Unix process owner.
	if id == "" {
		return true
	}
	for _, machine := range st.Machines {
		if machine.ID == id && machine.User == user {
			return true
		}
	}
	return false
}

func (s *Service) installSession(st State, uid uint32, q Command, user User, id string) View {
	if existing := s.ownerSession(q.Owner); existing != "" {
		if current := s.sessions[existing]; current.User == user.ID && current.Machine == q.MachineID {
			id = existing
		} else {
			delete(s.sessions, existing)
			delete(s.pendingRecovery, existing)
		}
	}
	current := s.sessions[id]
	current.Owner, current.UID, current.Epoch = q.Owner, uid, user.Epoch
	current.User, current.Machine = user.ID, q.MachineID
	if user.MustChangePassword {
		current.Expires = s.now().Add(provisionalSessionTTL)
		if user.ProvisionalUntil.Before(current.Expires) {
			current.Expires = user.ProvisionalUntil
		}
	}
	if current.Machine != "" && current.Activation == "" {
		current.Profile, current.Activation = st.Account.Profile, id
	}
	s.sessions[id] = current
	v := s.sessionView(st, id)
	v.Authenticated, v.Session = true, id
	return v
}

func (s *Service) sessionCompany(st State, v session) (string, string) {
	if v.Machine != "" {
		return v.Profile, v.Activation
	}
	return st.Account.Profile, s.activation
}

func (s *Service) sessionView(st State, sessionID string) View {
	v := s.view(st)
	current := s.sessions[sessionID]
	v.Profile, v.Activation = s.sessionCompany(st, current)
	u := st.principal(current.User)
	v.Name, v.Role, v.MustChangePassword = u.Name, u.Role, u.MustChangePassword
	return v
}

func (s *Service) MachineKeys(ctx context.Context) ([]string, Code) {
	machines, c := s.AuthorizedMachines(ctx)
	if c != OK {
		return nil, c
	}
	keys := make([]string, 0, len(machines))
	for _, machine := range machines {
		keys = append(keys, machine.Key)
	}
	return keys, OK
}

func (s *Service) AuthorizedMachines(ctx context.Context) ([]Machine, Code) {
	st, c := s.store.Read(ctx)
	if c != OK {
		return nil, c
	}
	return st.authorizedMachines(), OK
}

func (st State) authorizedMachines() []Machine {
	out := make([]Machine, 0, len(st.Machines))
	for _, machine := range st.Machines {
		if st.principal(machine.User).active() {
			out = append(out, machine)
		}
	}
	return out
}

func (s *Service) CollectorSSHIdentities(ctx context.Context) ([]Machine, []Invitation, Code) {
	st, c := s.store.Read(ctx)
	if c != OK {
		return nil, nil, c
	}
	return st.authorizedMachines(), st.activeInvitations(s.now()), OK
}

func (s *Service) CollectorExportAllowed(ctx context.Context, uid uint32, q Command) Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, code := s.store.Read(ctx)
	if code != OK {
		return code
	}
	if code = s.authorized(st, uid, q); code != OK {
		return code
	}
	if st.principal(s.sessions[q.Session].User).Role != RoleAdmin {
		return Unauthorized
	}
	return OK
}

func (s *Service) AuthorizeAdminSession(ctx context.Context, uid uint32, q Command) (string, Code) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, code := s.store.Read(ctx)
	if code != OK {
		return "", code
	}
	if code = s.authorized(st, uid, q); code != OK {
		return "", code
	}
	if q.Profile == "" || q.ExpectedProfile != q.Profile || q.ExpectedActivation != q.Activation {
		return "", Changed
	}
	if len(s.pendingRecovery) > 0 {
		return "", Busy
	}
	p := st.principal(s.sessions[q.Session].User)
	if p.Role != RoleAdmin {
		return "", Unauthorized
	}
	return p.Name, OK
}

func (s *Service) SetCollectionPaused(ctx context.Context, uid uint32, q Command, paused bool) Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.adminUpdate(ctx, uid, q, func(st *State) Code {
		st.CollectionPaused = paused
		return OK
	})
}

func (s *Service) CollectionPaused(ctx context.Context) (bool, Code) {
	st, code := s.store.Read(ctx)
	return st.CollectionPaused || (st.Account != nil && st.PausedCompanies[st.Account.Profile]), code
}

func (s *Service) SetCompanyCollectionPaused(ctx context.Context, uid uint32, q Command, paused bool) Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ValidCompanyID(q.Profile) {
		return Invalid
	}
	return s.adminUpdate(ctx, uid, q, func(st *State) Code {
		if st.PausedCompanies == nil {
			st.PausedCompanies = make(map[string]bool)
		}
		if paused {
			st.PausedCompanies[q.Profile] = true
		} else {
			delete(st.PausedCompanies, q.Profile)
		}
		return OK
	})
}

func (s *Service) OpenMigratedAdmin(ctx context.Context, uid uint32, q Command) (View, Code) {
	st, code := s.store.Read(ctx)
	if code != OK {
		return View{}, code
	}
	return s.open(ctx, uid, q, rememberGrant, st.principal(""))
}

func (s *Service) Actor(ctx context.Context, uid uint32, q Command) (string, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, code := s.store.Read(ctx)
	if code != OK || s.authorized(st, uid, q) != OK {
		return "", ""
	}
	session := s.sessions[q.Session]
	name := st.principal(session.User).Name
	for _, machine := range st.Machines {
		if machine.ID == session.Machine {
			return name, machine.Name
		}
	}
	return name, ""
}

func (s *Service) collectorUsers(st State, q Command) (View, Code) {
	if st.principal(s.sessions[q.Session].User).Role != RoleAdmin {
		return View{}, Unauthorized
	}
	v := s.sessionView(st, q.Session)
	v.Authenticated = true
	v.Users, v.Machines = []UserSummary{}, []MachineSummary{}
	for _, u := range append([]User{st.principal("")}, st.Users...) {
		count := 0
		for _, m := range st.Machines {
			if m.User == u.ID {
				count++
			}
		}
		v.Users = append(v.Users, UserSummary{u.Name, u.Role, u.Disabled, u.InviteUntil, u.LastAccess, count, u.NeedsMachineInvite})
	}
	for _, m := range st.Machines {
		u := st.principal(m.User)
		v.Machines = append(v.Machines, MachineSummary{m.ID, m.Name, u.Name, m.RegisteredAt, m.LastAccess, u.Disabled, m.ID == q.MachineID})
	}
	return v, OK
}

func userIndex(users []User, name string) int {
	for i, u := range users {
		if u.Name == name {
			return i
		}
	}
	return -1
}

func machineKeyExists(machines []Machine, key string) bool {
	for _, machine := range machines {
		if machineKeyMaterial(machine.Key) == machineKeyMaterial(key) {
			return true
		}
	}
	return false
}

func machineIndex(machines []Machine, target string, byName bool) int {
	for i, m := range machines {
		identity := m.ID
		if byName {
			identity = m.Name
		}
		if identity == target {
			return i
		}
	}
	return -1
}

func withoutMachine(machines []Machine, index int) []Machine {
	copyOfMachines := append([]Machine(nil), machines...)
	return append(copyOfMachines[:index], copyOfMachines[index+1:]...)
}
