package equipment

import "context"

const CodePingSessionChanged Code = "PING_SESSION_CHANGED"

type SessionIdentity struct {
	Login   string `json:"login"`
	Caller  string `json:"caller_id"`
	Address string `json:"address,omitempty"`
}

func SameSessionIdentity(a, b *SessionIdentity) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func IdentityOfSession(row PPRow) SessionIdentity {
	return SessionIdentity{Login: row.Login, Caller: row.Caller, Address: row.Address}
}

func (id SessionIdentity) Resolve(concentrator string, sessions []EnlaceSession) (EnlaceSession, Code) {
	session, found := LoginByCaller(id.Caller, sessions)
	if !found || session.Concentrator != concentrator || session.Row.Login != id.Login ||
		(id.Address != "" && session.Row.Address != id.Address) {
		return EnlaceSession{}, CodePingSessionChanged
	}
	return session, OK
}

func CurrentSessionIdentity(ctx context.Context, store EnlaceStore, profile, concentrator string,
	id SessionIdentity,
) (EnlaceSession, Code) {
	sessions, code := store.EnlaceSessions(ctx, profile)
	if code != OK {
		return EnlaceSession{}, code
	}
	return id.Resolve(concentrator, sessions)
}
