package access

import (
	"context"
	"infradesktop/internal/modules/foundation"
)

// WithAuthorization protects a short local operation and publication against
// logout/reset/company switches. Its callback must never perform network IO.
func (s *Service) WithAuthorization(ctx context.Context, uid uint32, q Command, fn func(uint64) Code) Code {
	// Keep the authorization stable through the callback. Writes, revocation
	// and activation changes retain exclusive access.
	if q.ReadOnly {
		s.mu.RLock()
		defer s.mu.RUnlock()
	} else {
		s.mu.Lock()
		defer s.mu.Unlock()
	}
	return s.withAuthorizedState(ctx, uid, q, func(State) Code { return fn(s.authorizationVersion) })
}

// WithAdministrator runs a write while the same lease verifies the actor's role.
func (s *Service) WithAdministrator(ctx context.Context, uid uint32, q Command, fn func(uint64, string) Code) Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.withAuthorizedState(ctx, uid, q, func(st State) Code {
		actor := st.principal(s.sessions[q.Session].User)
		if actor.Role != RoleAdmin {
			return Code(foundation.Denied)
		}
		return fn(s.authorizationVersion, actor.Name)
	})
}

func (s *Service) withAuthorizedState(ctx context.Context, uid uint32, q Command, fn func(State) Code) Code {
	st, c := s.store.Read(ctx)
	if c != OK {
		return c
	}
	if c = s.authorized(st, uid, q); c != OK {
		return c
	}
	if q.Profile == "" || q.ExpectedProfile != q.Profile || q.ExpectedActivation != q.Activation {
		return Changed
	}
	if len(s.pendingRecovery) > 0 {
		return Busy
	}
	return fn(st)
}
