package pulse

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

type apRegistrationRequest struct {
	profile, id string
	since       time.Time
	entry       *readEntry
}

type apRegistrationReply struct {
	reading *equipment.RadioReading
	code    equipment.Code
	entry   *readEntry
	changed <-chan struct{}
}

// A waiter shares the collector connection. A notification can also mean that
// a regular read took over, so a cancelled demand is never the final receipt.
func (c *ReadCollector) OpenAPRegistration(ctx context.Context, profile, id string) (*equipment.RadioReading, equipment.Code) {
	ctx, cancel := context.WithTimeout(ctx, equipment.QueryBudget)
	defer cancel()
	q := apRegistrationRequest{profile: profile, id: id, since: time.Now()}
	retry := time.NewTicker(APRegistrationInterval / 4)
	defer retry.Stop()
	for ctx.Err() == nil {
		reply := c.requestAPRegistration(q)
		if reply.entry == nil {
			return reply.reading, reply.code
		}
		q.entry = reply.entry
		select {
		case <-reply.changed:
		case <-retry.C:
		case <-q.entry.ctx.Done():
			return nil, equipment.APRegistrationUnreachable
		case <-ctx.Done():
		}
	}
	return nil, equipment.APRegistrationTimeout
}

func (c *ReadCollector) requestAPRegistration(q apRegistrationRequest) apRegistrationReply {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[q.id]
	if c.closed || c.profile != q.profile || e == nil || e.target.Role != equipment.RoleAP ||
		(q.entry != nil && e != q.entry) {
		return apRegistrationReply{code: equipment.APRegistrationUnreachable}
	}
	now := time.Now()
	if code := e.registrationConnectionFault(); code != equipment.OK {
		return apRegistrationReply{code: code}
	}
	if r, code, ready := e.openRegistrationResult(q, now); ready {
		return apRegistrationReply{reading: r, code: code}
	}
	if !e.registration.running && !e.busy {
		session, ok := e.session.(APRegistrationSession)
		if !ok {
			return apRegistrationReply{code: equipment.APRegistrationUnreachable}
		}
		if now.Sub(e.registration.started) >= APRegistrationInterval {
			select {
			case c.registrationSlots <- struct{}{}:
				c.startDemandedAP(q.profile, e, session, now)
			default:
			}
		}
	}
	return apRegistrationReply{entry: e, changed: e.registrationChanged()}
}

func (e *readEntry) openRegistrationResult(q apRegistrationRequest, now time.Time) (*equipment.RadioReading, equipment.Code, bool) {
	s := e.registration
	afterRequest := !s.completedStart.IsZero() && !s.completedStart.Before(q.since)
	recent := q.entry == nil && !e.busy && now.Sub(s.completedAt) <= APRegistrationInterval
	if !afterRequest && !recent {
		return nil, equipment.OK, false
	}
	switch s.code {
	case equipment.OK:
		return s.reading, equipment.OK, s.reading != nil
	case equipment.APRegistrationStationMode, equipment.APRegistrationAuthFailed, equipment.TrustChanged, equipment.Revision:
		return nil, s.code, true
	default:
		return nil, s.code, false
	}
}

func (e *readEntry) registrationConnectionFault() equipment.Code {
	switch e.value.Fault {
	case ReadRefused:
		return equipment.APRegistrationAuthFailed
	case ReadKeyChanged:
		return equipment.TrustChanged
	}
	return equipment.OK
}
