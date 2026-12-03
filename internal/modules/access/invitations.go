package access

import (
	"context"
	"strings"
	"time"
)

type invitationKeyIssuer interface {
	InvitationKey(string) (string, Code)
}

func (s *Service) invitationKey(code string) (string, Code) {
	if issuer, ok := s.crypto.(invitationKeyIssuer); ok {
		return issuer.InvitationKey(code)
	}
	return "", OK
}

func (s *Service) inviteUser(ctx context.Context, uid uint32, q Command) (View, Code) {
	if !ValidName(q.Name) || (q.Role != RoleAdmin && q.Role != RoleTechnician) {
		return View{}, Invalid
	}
	code, c := s.crypto.Token()
	if c != OK {
		return View{}, c
	}
	id, c := s.crypto.Token()
	if c != OK {
		return View{}, c
	}
	key, c := s.invitationKey(code)
	if c != OK {
		return View{}, c
	}
	expires := s.now().Add(inviteTTL)
	c = s.adminUpdate(ctx, uid, q, func(st *State) Code {
		if st.loginPrincipal(q.Name).Name != "" {
			return Conflict
		}
		if len(st.Users) >= 100 {
			return Limited
		}
		st.Users = append(append([]User(nil), st.Users...), User{
			ID: id, Name: q.Name, Role: q.Role, InviteDigest: s.crypto.Digest(code),
			InviteUntil: expires, InviteKey: key,
		})
		return OK
	})
	if c != OK {
		return View{}, c
	}
	return View{Invite: code, InviteUntil: expires}, OK
}

func (s *Service) adminUpdate(ctx context.Context, uid uint32, q Command, apply func(*State) Code) Code {
	return s.store.Update(ctx, func(st *State) Code {
		if c := s.authorized(*st, uid, q); c != OK {
			return c
		}
		if st.principal(s.sessions[q.Session].User).Role != RoleAdmin {
			return Unauthorized
		}
		return apply(st)
	})
}

func (s *Service) changeInvitation(ctx context.Context, uid uint32, q Command) (View, Code) {
	var code string
	var c Code
	if q.Op == "access.invite-renew" {
		code, c = s.crypto.Token()
		if c != OK {
			return View{}, c
		}
	}
	key := ""
	var expires time.Time
	if code != "" {
		key, c = s.invitationKey(code)
		if c != OK {
			return View{}, c
		}
	}
	c = s.adminUpdate(ctx, uid, q, func(st *State) Code {
		i := st.userIndex(q.User)
		if i < 0 || st.Users[i].Disabled || (st.Users[i].Epoch != 0 && !st.Users[i].NeedsMachineInvite) {
			return Invalid
		}
		st.Users = append([]User(nil), st.Users...)
		if code == "" {
			if st.Users[i].Epoch == 0 {
				st.Users = append(st.Users[:i], st.Users[i+1:]...)
			} else {
				st.Users[i].InviteDigest, st.Users[i].InviteKey, st.Users[i].InviteUntil = nil, "", time.Time{}
			}
		} else {
			st.Users[i].InviteDigest = s.crypto.Digest(code)
			st.Users[i].InviteKey = key
			expires = s.now().Add(inviteTTL)
			st.Users[i].InviteUntil = expires
		}
		return OK
	})
	if c != OK {
		return View{}, c
	}
	return View{Invite: code, InviteUntil: expires}, OK
}

func validInviteRedemption(q Command) bool {
	return len(q.Invite) == 64 && ValidPassword(q.Password) && ValidName(q.Machine) &&
		len(q.MachineKey) <= 512 && strings.HasPrefix(q.MachineKey, "ssh-ed25519 ") &&
		!strings.ContainsAny(q.MachineKey, "\r\n\t\x00")
}

func (s *Service) redeemInvitation(ctx context.Context, uid uint32, q Command) (View, Code) {
	if !validInviteRedemption(q) {
		return View{}, Invalid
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
	st, c := s.store.Read(ctx)
	if c != OK {
		return View{}, c
	}
	i := s.invitedUser(st, q)
	if i < 0 {
		return View{}, InviteUnavailable
	}
	verified := st.Users[i]
	pw := verified.Password
	if verified.Epoch == 0 {
		pw, c = s.crypto.Hash(q.Password)
		if c != OK {
			return View{}, c
		}
	} else if !s.crypto.Verify(q.Password, pw) {
		return View{}, InviteUnavailable
	}
	if s.revokedMachineKey(st, q.MachineKey) {
		return View{}, Conflict
	}
	id, c := s.crypto.Token()
	if c != OK {
		return View{}, c
	}
	return s.commitInvitation(ctx, uid, q, id, verified, pw)
}

func (s *Service) commitInvitation(ctx context.Context, uid uint32, q Command, id string, verified User, pw Verifier) (View, Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneExpiredSessions()
	if len(s.sessions) >= 32 && s.ownerSession(q.Owner) == "" {
		return View{}, Busy
	}
	var redeemed User
	var st State
	var c Code
	c = s.store.Update(ctx, func(current *State) Code {
		redeemed, c = s.redeemUser(current, q, verified, pw, id)
		st = *current
		return c
	})
	if c != OK {
		return View{}, c
	}
	if q.MachineID != "" {
		return View{Name: redeemed.Name, Role: redeemed.Role}, OK
	}
	return s.installSession(st, uid, q, redeemed, id), OK
}

func (s *Service) invitedUser(st State, q Command) int {
	digest, now := s.crypto.Digest(q.Invite), s.now()
	for i, u := range st.Users {
		if !u.Disabled && now.Before(u.InviteUntil) &&
			(q.InvitationID == "" || u.ID == q.InvitationID) && s.crypto.Equal(digest, u.InviteDigest) {
			return i
		}
	}
	return -1
}

func (s *Service) redeemUser(st *State, q Command, verified User, pw Verifier, id string) (User, Code) {
	i := s.invitedUser(*st, q)
	if i < 0 || st.Users[i].ID != verified.ID || st.Users[i].Epoch != verified.Epoch ||
		!s.crypto.Equal(st.Users[i].Password.Hash, verified.Password.Hash) {
		return User{}, InviteUnavailable
	}
	if machineKeyExists(st.Machines, q.MachineKey) || s.revokedMachineKey(*st, q.MachineKey) {
		return User{}, Conflict
	}
	st.Users = append([]User(nil), st.Users...)
	u := &st.Users[i]
	if u.Epoch == 0 {
		u.Password, u.Epoch = pw, 1
		id = u.ID
	}
	u.NeedsMachineInvite = false
	u.InviteDigest, u.InviteUntil = nil, time.Time{}
	u.InviteKey = ""
	u.LastAccess = s.now()
	st.Machines = append(append([]Machine(nil), st.Machines...), Machine{
		ID: id, User: u.ID, Name: q.Machine, Key: q.MachineKey,
		RegisteredAt: u.LastAccess, LastAccess: u.LastAccess,
	})
	return *u, OK
}

func machineKeyMaterial(key string) string {
	fields := strings.Fields(key)
	if len(fields) < 2 {
		return key
	}
	return fields[0] + " " + fields[1]
}

func (s *Service) revokedMachineKey(st State, key string) bool {
	digest := s.crypto.Digest(machineKeyMaterial(key))
	for _, revoked := range st.RevokedMachineKeys {
		if s.crypto.Equal(digest, revoked) {
			return true
		}
	}
	return false
}
