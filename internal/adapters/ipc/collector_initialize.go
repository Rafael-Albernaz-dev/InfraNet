package ipc

import (
	"context"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

const collectorInitializeOp = "collector.initialize"

type CollectorAdminSetup struct {
	Admin, Password, Company string
}

func (c *AccountClient) InitializeCollector(ctx context.Context, setup CollectorAdminSetup) Response {
	return c.Call(ctx, Request{Op: collectorInitializeOp, Name: setup.Admin, Password: setup.Password, User: setup.Company})
}

func (s *Server) initializeCollectorRelay(ctx context.Context, q Request) Response {
	out := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Denied}
	if !s.collector.bootstrapAllowed(ctx, q.machineID) {
		return out
	}
	v, code := s.account.InitializeCollector(ctx, access.CollectorSetup{
		CompanyID: uuid.NewString(), Company: q.User, Admin: q.Name, Password: q.Password, Machine: s.collector.bootstrap.machine(),
	})
	out.Code = foundation.Code(code)
	if code != access.OK {
		return out
	}
	if err := s.collector.syncKeys(ctx, s.account); err != nil {
		out.Code = foundation.Unavailable
		return out
	}
	out.Data = accessData(v, s.identity.Instance, int64(time.Since(s.started)/time.Second))
	return out
}
