package ipc

import (
	"context"

	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/foundation"
)

const inspectDBStatsOp = "inspect.db-stats"

func init() {
	// The shared inspector validates this operation with an empty input object.
	inspectFields[inspectDBStatsOp] = []string{}
}

func (s *Server) inspectDBStats(ctx context.Context, uid uint32, q Request, owner string) Response {
	ctx, cancel := context.WithTimeout(ctx, storage.DBStatsBudget)
	defer cancel()
	scope := inspectScopeFromRequest(q, owner)
	scope.ReadOnly = true
	if code := s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	st := s.ensureInspect()
	if !st.dbStatsRunning.CompareAndSwap(false, true) {
		return inspectError(q, foundation.Busy)
	}
	defer st.dbStatsRunning.Store(false)
	st.mu.Lock()
	read := st.hooks.DBStats
	st.mu.Unlock()
	if read == nil {
		return inspectError(q, foundation.Unavailable)
	}
	stats, code := read(ctx, scope.Profile)
	if code != foundation.OK {
		return inspectError(q, code)
	}
	if code = s.authorizeInspect(ctx, uid, scope); code != foundation.OK {
		return inspectError(q, code)
	}
	if ctx.Err() != nil {
		return inspectError(q, foundation.Deadline)
	}
	r := s.inspectResponse(q, nil)
	r.Data.InspectDBStats = stats
	return r
}

func (c *InspectClient) DBStats(ctx context.Context) (*storage.DBStats, foundation.Code) {
	r := c.authCall(ctx, Request{Op: inspectDBStatsOp, Inspect: &InspectInput{}})
	if r.Code != foundation.OK {
		return nil, r.Code
	}
	if r.Data == nil || r.Data.InspectDBStats == nil {
		return nil, foundation.Unavailable
	}
	return r.Data.InspectDBStats, foundation.OK
}
