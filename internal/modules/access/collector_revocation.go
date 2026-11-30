package access

import (
	"context"
)

func isCollectorAccountAction(op string) bool {
	switch op {
	case "access.user-invite", "access.invite-cancel", "access.invite-renew", "access.user-reset",
		"access.user-disable", "access.user-enable", "access.machine-revoke":
		return true
	}
	return false
}

func (s *Service) logoutCollectorUser(ctx context.Context, q Command) (View, Code) {
	user := s.sessions[q.Session].User
	if c := s.store.Update(ctx, func(st *State) Code {
		st.removeGrants(user, "")
		return OK
	}); c != OK {
		return View{}, c
	}
	for id, current := range s.sessions {
		if current.User == user {
			delete(s.sessions, id)
			delete(s.pendingRecovery, id)
		}
	}
	return View{Theme: "light", Companies: []Company{}}, OK
}

func (s *Service) collectorAccountAction(ctx context.Context, uid uint32, q Command) (View, Code) {
	switch q.Op {
	case "access.user-invite":
		return s.inviteUser(ctx, uid, q)
	case "access.invite-cancel", "access.invite-renew":
		return s.changeInvitation(ctx, uid, q)
	case "access.user-reset":
		return s.provisionalPassword(ctx, uid, q)
	case "access.user-disable", "access.user-enable":
		return View{}, s.setUserEnabled(ctx, uid, q)
	case "access.machine-revoke":
		return View{}, s.revokeMachine(ctx, uid, q)
	default:
		return View{}, Invalid
	}
}

func (s *Service) setUserEnabled(ctx context.Context, uid uint32, q Command) Code {
	return s.adminUpdate(ctx, uid, q, func(st *State) Code {
		i := st.userIndex(q.User)
		if i < 0 || st.Users[i].Epoch == 0 {
			return Invalid
		}
		st.Users = append([]User(nil), st.Users...)
		u := &st.Users[i]
		disabled := q.Op == "access.user-disable"
		if u.Disabled != disabled {
			u.Disabled = disabled
			u.Epoch++
			st.removeGrants(u.ID, "")
		}
		return OK
	})
}

func (s *Service) provisionalPassword(ctx context.Context, uid uint32, q Command) (View, Code) {
	// Authorize before performing the deliberately expensive password hash.
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	if s.authorized(st, uid, q) != OK || st.principal(s.sessions[q.Session].User).Role != RoleAdmin {
		return View{}, Unauthorized
	}
	secret, c := s.crypto.Token()
	if c != OK {
		return View{}, c
	}
	pw, c := s.crypto.Hash(secret)
	if c != OK {
		return View{}, c
	}
	c = s.adminUpdate(ctx, uid, q, func(st *State) Code {
		i := st.userIndex(q.User)
		if i < 0 || st.Users[i].Epoch == 0 {
			return Invalid
		}
		st.Users = append([]User(nil), st.Users...)
		u := &st.Users[i]
		u.Password, u.MustChangePassword = pw, true
		u.Epoch++
		st.removeGrants(u.ID, "")
		return OK
	})
	if c != OK {
		return View{}, c
	}
	return View{Provisional: secret}, OK
}

func (s *Service) revokeMachine(ctx context.Context, uid uint32, q Command) Code {
	return s.adminUpdate(ctx, uid, q, func(st *State) Code {
		index := machineIndex(st.Machines, q.Machine, false)
		if index < 0 {
			index = machineIndex(st.Machines, q.Machine, true)
		}
		if index < 0 {
			return Invalid
		}
		m := st.Machines[index]
		digest := s.crypto.Digest(machineKeyMaterial(m.Key))
		st.RevokedMachineKeys = append(append([][]byte(nil), st.RevokedMachineKeys...), digest)
		if i := st.userIndex(st.principal(m.User).Name); i >= 0 {
			st.Users = append([]User(nil), st.Users...)
			st.Users[i].NeedsMachineInvite = true
		}
		st.Machines = withoutMachine(st.Machines, index)
		st.removeGrants(m.User, m.ID)
		return OK
	})
}

func (st *State) removeGrants(user, machine string) {
	remaining := make([]Grant, 0, len(st.Grants))
	for _, grant := range st.Grants {
		if grant.User != user || (machine != "" && machine != grant.Machine) {
			remaining = append(remaining, grant)
		}
	}
	st.Grants = remaining
}
