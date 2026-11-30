package access

import (
	"context"
	"time"
)

func (s *Service) changePassword(ctx context.Context, uid uint32, q Command) (View, Code) {
	user, code := s.passwordPrincipal(ctx, uid, q)
	if code != OK {
		return View{}, code
	}
	if !ValidPassword(q.Password) {
		return View{}, Invalid
	}
	provisional := q.Op == "access.finish-provisional"
	if provisional && !user.MustChangePassword {
		return View{}, Unauthorized
	}
	if !provisional && !validExistingPassword(q.CurrentPassword) {
		return View{ErrorReason: WrongPasswordReason}, Unauthorized
	}
	select {
	case s.kdf <- struct{}{}:
		defer func() { <-s.kdf }()
	default:
		return View{}, Busy
	}
	if code = s.reserve(ctx); code != OK {
		return View{}, code
	}
	if !provisional && !s.crypto.Verify(q.CurrentPassword, user.Password) {
		return View{ErrorReason: WrongPasswordReason}, Unauthorized
	}
	verifier, code := s.crypto.Hash(q.Password)
	if code != OK {
		return View{}, code
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var st State
	code = s.store.Update(ctx, func(current *State) Code {
		c := s.commitPasswordChange(current, uid, q, user, verifier)
		st = *current
		return c
	})
	if code != OK {
		return View{}, code
	}
	v := s.sessionView(st, q.Session)
	v.Authenticated = true
	return v, OK
}

func (s *Service) passwordPrincipal(ctx context.Context, uid uint32, q Command) (User, Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, c := s.store.Read(ctx)
	if c == OK {
		c = s.authorizeSession(st, uid, q, true)
	}
	if c == OK {
		c = s.checkPendingRenewal(q)
	}
	return st.principal(s.sessions[q.Session].User), c
}

func (s *Service) commitPasswordChange(st *State, uid uint32, q Command, old User, pw Verifier) Code {
	if c := s.authorizeSession(*st, uid, q, true); c != OK {
		return c
	}
	u := st.principal(s.sessions[q.Session].User)
	if u.ID != old.ID || u.Epoch != old.Epoch || !s.crypto.Equal(u.Password.Hash, old.Password.Hash) ||
		!s.crypto.Equal(u.Password.Salt, old.Password.Salt) {
		return Unauthorized
	}
	st.setPrincipalPassword(u, pw)
	st.Failures = 0
	st.NextAttempt = time.Time{}
	return OK
}
