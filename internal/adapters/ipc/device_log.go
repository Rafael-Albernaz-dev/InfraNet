package ipc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/terminal"
	"time"
)

var deviceLogFields = map[string][]string{
	"log.list": {"device_id", "category", "problems", "login", "period", "from", "to", "offset", "limit"},
	"log.read": {"device_id"},
}

// ignored: only the presence outcome is needed here.
func isDeviceLog(op string) bool { _, ok := deviceLogFields[op]; return ok }

func AttachDeviceLog(s *Server, store equipment.DeviceLogStore, reader equipment.DeviceLogReader) {
	s.deviceLog = store
	s.deviceLogReader = reader
}

func validateDeviceLog(b []byte, q Request, fields map[string]json.RawMessage) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	keys := []string{"version", "request_id", "op", "capability", "contract_revision", "session", "profile_id",
		"activation_id", "expected_profile", "expected_activation", "device_log"}
	if len(fields) != len(keys) || q.DeviceLog == nil ||
		!access.ValidCompanyID(q.ExpectedProfile) || !validID(q.ExpectedActivation) {
		return q, foundation.Invalid
	}
	for _, key := range keys {
		// ignored: only field presence is checked here.
		if _, ok := fields[key]; !ok {
			return q, foundation.Invalid
		}
	}
	if !strictPPObject(fields["device_log"], deviceLogFields[q.Op]) {
		return q, foundation.Invalid
	}
	var in equipment.LogInput
	if strict(fields["device_log"], &in) != nil || !validDeviceLogInput(q.Op, in) {
		return q, foundation.Invalid
	}
	q.DeviceLog = &in
	return q, foundation.OK
}

func validDeviceLogInput(op string, in equipment.LogInput) bool {
	if op == "log.read" {
		return access.ValidCompanyID(in.DeviceID)
	}
	if in.DeviceID != "" && !access.ValidCompanyID(in.DeviceID) {
		return false
	}
	if !validLogPeriod(in.Period) || !validLogCategory(in.Category) || !validLogLogin(in.Login) || !validLogWindow(in) {
		return false
	}
	return in.Offset >= 0 && in.Limit >= 0 && in.Limit <= equipment.LogMaxLimit
}

func validLogWindow(in equipment.LogInput) bool {
	if in.From == "" && in.To == "" {
		return true
	}
	from, fromErr := time.Parse(time.RFC3339Nano, in.From)
	to, toErr := time.Parse(time.RFC3339Nano, in.To)
	return in.DeviceID != "" && fromErr == nil && toErr == nil && to.After(from) && to.Sub(from) <= time.Hour
}

func validLogLogin(login string) bool {
	if len(login) > 128 {
		return false
	}
	for _, r := range login {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validLogPeriod(period string) bool {
	switch period {
	case "", equipment.LogPeriod1h, equipment.LogPeriod24h,
		equipment.LogPeriod7d, equipment.LogPeriod30d, equipment.LogPeriod90d:
		return true
	default:
		return false
	}
}

func validLogCategory(cat string) bool {
	switch cat {
	case "", "ppp", "interface", "wireless", "system", "access", "config", "script", "dhcp", "routing", terminal.Category:
		return true
	default:
		return false
	}
}

func logPeriodFrom(now time.Time, period string) time.Time {
	switch period {
	case equipment.LogPeriod24h:
		return now.Add(-24 * time.Hour)
	case equipment.LogPeriod7d:
		return now.Add(-7 * 24 * time.Hour)
	case equipment.LogPeriod30d:
		return now.Add(-30 * 24 * time.Hour)
	case equipment.LogPeriod90d:
		return now.Add(-90 * 24 * time.Hour)
	default:
		return now.Add(-time.Hour)
	}
}

func (s *Server) dispatchDeviceLog(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if q.DeviceLog == nil {
		r.Code = foundation.Unavailable
		return r
	}
	if subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		r.Code = foundation.Unauthenticated
		return r
	}
	s.reapSessionsFor(q)
	scope := capabilityScope(q, owner)
	if q.Op == "log.read" {
		return s.dispatchDeviceLogRead(ctx, uid, q, scope)
	}
	return s.dispatchDeviceLogList(ctx, uid, q, scope)
}

func (s *Server) dispatchDeviceLogList(
	ctx context.Context, uid uint32, q Request, scope access.Command,
) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Unavailable}
	if s.deviceLog == nil {
		return r
	}
	var view equipment.LogView
	code := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code {
		return s.loadDeviceLogView(ctx, q.Profile, *q.DeviceLog, &view)
	})
	r.Code = foundation.Code(code)
	if code != access.OK {
		return r
	}
	encoded, err := json.Marshal(view)
	if err != nil || len(encoded) > clientFrameLimit(q.Op, true)-4096 {
		r.Code = foundation.Code(equipment.Limit)
		return r
	}
	r.Data = &Data{
		ContractRevision: ProductRevision, ProductVersion: ProductVersion,
		Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
		Authenticated: true, DeviceLog: &view,
	}
	return r
}

func (s *Server) dispatchDeviceLogRead(
	ctx context.Context, uid uint32, q Request, scope access.Command,
) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Unavailable}
	if s.deviceLogReader == nil {
		return r
	}
	code := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code {
		return access.Code(s.deviceLogReader.ReadDeviceLog(ctx, q.Profile, q.DeviceLog.DeviceID))
	})
	r.Code = foundation.Code(code)
	if code != access.OK {
		return r
	}
	r.Data = &Data{
		ContractRevision: ProductRevision, ProductVersion: ProductVersion,
		Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
		Authenticated: true,
	}
	return r
}

func (s *Server) loadDeviceLogView(
	ctx context.Context, company string, in equipment.LogInput, out *equipment.LogView,
) access.Code {
	now := time.Now().UTC()
	limit := in.Limit
	if limit <= 0 || limit > equipment.LogMaxLimit {
		limit = equipment.LogMaxLimit
	}
	from, to := equipment.PPTime(logPeriodFrom(now, in.Period)), ""
	if in.From != "" {
		// ignored: input timestamps have already passed IPC validation.
		start, _ := time.Parse(time.RFC3339Nano, in.From)
		// ignored: input timestamps have already passed IPC validation.
		end, _ := time.Parse(time.RFC3339Nano, in.To)
		from, to = equipment.PPTime(start), equipment.PPTime(end)
	}
	rows, total, code := s.deviceLog.ListDeviceLog(ctx, company, equipment.LogQuery{
		DeviceID: in.DeviceID,
		Category: in.Category,
		Problems: in.Problems,
		Login:    in.Login,
		From:     from,
		To:       to,
		Offset:   in.Offset,
		Limit:    limit,
	})
	if code != equipment.OK {
		return access.Code(code)
	}
	*out = equipment.LogView{
		Rows:  rows,
		Total: total,
		More:  in.Offset+len(rows) < total,
		At:    equipment.PPTime(now),
	}
	return access.OK
}
