package ipc

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"time"
)

func (s *Server) handleInspectLog(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.equipment == nil || q.Inspect == nil {
		return r
	}
	if s.deviceLog == nil {
		r.Code = foundation.Unavailable
		return r
	}
	scope := access.Command{
		Owner: owner, Session: q.Session, Profile: q.Profile, Activation: q.Activation,
		ExpectedProfile: q.ExpectedProfile, ExpectedActivation: q.ExpectedActivation,
	}
	if c := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code { return access.OK }); c != access.OK {
		r.Code = foundation.Code(c)
		return r
	}
	dev, code := s.findInspectDevice(ctx, uid, scope, q.Inspect.DeviceID)
	if code != equipment.OK {
		r.Code = foundation.Code(code)
		return r
	}
	since := time.Duration(q.Inspect.SinceSeconds) * time.Second
	if since <= 0 {
		since = 24 * time.Hour
	}
	// ignored: total count is not rendered by inspect log output.
	rows, _, listCode := s.deviceLog.ListDeviceLog(ctx, q.Profile, equipment.LogQuery{
		DeviceID: dev.ID,
		Category: q.Inspect.Category,
		Problems: q.Inspect.Problems,
		From:     equipment.PPTime(time.Now().UTC().Add(-since)),
		Limit:    equipment.LogMaxLimit,
	})
	if listCode != equipment.OK {
		r.Code = foundation.Code(listCode)
		return r
	}
	logins, catalogCode := devicelog.CatalogLogins(func(in equipment.PPInput) (*equipment.PPView, equipment.Code) {
		v, code := s.equipment.HandlePP(ctx, equipment.Command{Op: "pppoe.ppp-list", UID: uid, Scope: scope}, in)
		return &v, code
	})
	if catalogCode != equipment.OK {
		r.Code = foundation.Unavailable
		return r
	}
	mask := devicelog.LoginMasker(logins)
	masked := make([]equipment.LogRow, len(rows))
	for i, row := range rows {
		row.Message = mask(row.Message)
		masked[i] = row
	}
	return Response{
		Version: 1, RequestID: q.RequestID, Code: foundation.OK,
		Data: &Data{
			ContractRevision: ProductRevision, ProductVersion: ProductVersion,
			Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
			Authenticated: true,
			Inspect:       &InspectView{Log: masked},
		},
	}
}

func (c *InspectClient) Log(
	ctx context.Context, target string, since time.Duration, category string, problems bool,
) ([]equipment.LogRow, foundation.Code) {
	// ignored: groups and error maps are not used when resolving a device for logs.
	devs, _, _, code := c.listRawDevices(ctx)
	if code != foundation.OK {
		return nil, code
	}
	// ignored: CPE ordinal is not needed for log output.
	d, _, ok := resolveInspectTargetDevice(devs, target)
	if !ok {
		return nil, foundation.Invalid
	}
	if since <= 0 {
		since = 24 * time.Hour
	}
	r := c.authCall(ctx, Request{
		Op: "inspect.log",
		Inspect: &InspectInput{
			DeviceID:     d.ID,
			Category:     category,
			Problems:     problems,
			SinceSeconds: int64(since / time.Second),
		},
	})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Inspect == nil {
		return nil, r.Code
	}
	return r.Data.Inspect.Log, foundation.OK
}
