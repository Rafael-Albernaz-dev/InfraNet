package access

import (
	"testing"
	"time"
)

func TestReapNotifiesInvalidationOnExpiredAndDeadSessions(t *testing.T) {
	for _, cause := range []string{"expired", "dead_owner"} {
		t.Run(cause, func(t *testing.T) {
			now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
			st := &sessionStore{state: State{Account: &Account{Epoch: 1, Profile: "company"}}}
			svc := New(st, &sessionCrypto{}, func() time.Time { return now }, 1000, "act-1")
			svc.sessions["sess-1"] = session{
				Owner: "owner-1", UID: 1000, Epoch: 1, Expires: now.Add(SessionTTL),
			}
			sig := svc.InvalidationSignal()
			if cause == "expired" {
				now = now.Add(SessionTTL)
				svc.Reap(func(string) bool { return true })
			} else {
				svc.Reap(func(string) bool { return false })
			}
			select {
			case <-sig:
			default:
				t.Fatalf("Reap did not close InvalidationSignal on %s", cause)
			}
		})
	}
}
