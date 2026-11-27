package pppoe

import (
	"context"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

func notifyPingWaiters(j *RunningJob) {
	if j.PingChanged != nil {
		close(j.PingChanged)
		j.PingChanged = nil
	}
}

func (s *Service) WaitPing(ctx context.Context, q Command, offset int) equipment.PingUpdate {
	for {
		if ctx.Err() != nil {
			return cancelledPing(ctx)
		}
		var update equipment.PingUpdate
		var changed <-chan struct{}
		code := s.inv.Authorized(ctx, q, func(version uint64) Code {
			q.Authority = version
			update, changed = s.pingUpdate(q, offset)
			return OK
		})
		if code != OK {
			return equipment.PingUpdate{Done: true, Code: code}
		}
		if changed == nil {
			return update
		}
		select {
		case <-ctx.Done():
			return cancelledPing(ctx)
		case <-changed:
		}
	}
}

func (s *Service) pingUpdate(q Command, offset int) (equipment.PingUpdate, <-chan struct{}) {
	s.inv.Mu.Lock()
	defer s.inv.Mu.Unlock()
	j := s.inv.Jobs[q.JobID]
	if j == nil || j.PPInput.Scope != equipment.PingWindowScope ||
		!inventory.SameScope(q, j.Command) || q.Authority != j.Command.Authority {
		return equipment.PingUpdate{Done: true, Code: Invalid}, nil
	}
	update := equipment.PingUpdate{Code: j.View.Code, Done: j.View.State != "RUNNING", Next: offset}
	if j.Read != nil && offset >= 0 && offset < len(j.Read.Rows) {
		update.Rows = append([]PPReadRow(nil), j.Read.Rows[offset:]...)
		update.Summary = j.Read.PingSummary
		update.Next = len(j.Read.Rows)
		return update, nil
	}
	if update.Done {
		return update, nil
	}
	if j.PingChanged == nil {
		j.PingChanged = make(chan struct{})
	}
	return equipment.PingUpdate{}, j.PingChanged
}

func cancelledPing(ctx context.Context) equipment.PingUpdate {
	if ctx.Err() == context.DeadlineExceeded {
		return equipment.PingUpdate{Done: true, Code: CodeDeadlineExceeded}
	}
	return equipment.PingUpdate{Done: true, Code: Cancelled}
}
