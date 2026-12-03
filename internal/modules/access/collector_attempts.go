package access

import (
	"strings"
	"sync"
	"time"
)

const collectorAttemptWindow = time.Minute

type collectorAttempts struct {
	mu                              sync.Mutex
	until                           time.Time
	global                          int
	machines, accounts, invitations map[string]int
}

func (a *collectorAttempts) reserve(now time.Time, q Command) Code {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !now.Before(a.until) {
		a.until = now.Add(collectorAttemptWindow)
		a.global = 0
		a.machines, a.accounts, a.invitations = make(map[string]int), make(map[string]int), make(map[string]int)
	}
	account := strings.ToLower(q.Name)
	if a.global >= 40 || a.machines[q.MachineID] >= 5 || (account != "" && a.accounts[account] >= 12) ||
		(q.InvitationID != "" && a.invitations[q.InvitationID] >= 5) {
		return Limited
	}
	a.global++
	a.machines[q.MachineID]++
	if account != "" {
		a.accounts[account]++
	}
	if q.InvitationID != "" {
		a.invitations[q.InvitationID]++
	}
	return OK
}
