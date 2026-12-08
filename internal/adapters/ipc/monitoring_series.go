package ipc

import (
	"context"
	"crypto/subtle"
	"encoding/json"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/monitoring"
)

type MonitoringSeriesInput struct {
	DeviceID  string `json:"device_id"`
	Kind      string `json:"kind,omitempty"`
	Window    string `json:"window,omitempty"`
	Interface string `json:"interface,omitempty"`
	Period    string `json:"period,omitempty"`
	FromUnix  int64  `json:"from_unix,omitempty"`
	ToUnix    int64  `json:"to_unix,omitempty"`
}

type MonitoringSeriesView struct {
	Series       *monitoring.SeriesResult       `json:"series,omitempty"`
	Interfaces   *monitoring.InterfacesResult   `json:"interfaces,omitempty"`
	Availability *monitoring.AvailabilityResult `json:"availability,omitempty"`
	APCapacity   *monitoring.APCapacityResult   `json:"ap_capacity,omitempty"`
	LogAnalysis  *monitoring.LogAnalysisResult  `json:"log_analysis,omitempty"`
}

var monitoringSeriesFields = map[string][]string{
	"monitoring.series":       {"device_id", "kind", "window", "interface", "from_unix", "to_unix"},
	"monitoring.interfaces":   {"device_id"},
	"monitoring.availability": {"device_id"},
	"monitoring.ap-capacity":  {"device_id", "window"},
	"monitoring.log-analysis": {"device_id", "period"},
}

// ignored: only map presence is needed.
func isMonitoringSeries(op string) bool { _, ok := monitoringSeriesFields[op]; return ok }

func AttachMonitoringSeries(s *Server, store monitoring.SeriesStore) { s.monitoringSeries = store }

func validateMonitoringSeries(
	_ []byte, q Request, fields map[string]json.RawMessage,
) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	keys := []string{"version", "request_id", "op", "capability", "contract_revision", "session", "profile_id",
		"activation_id", "expected_profile", "expected_activation", "monitoring"}
	if len(fields) != len(keys) || q.Monitoring == nil ||
		!access.ValidCompanyID(q.ExpectedProfile) || !validID(q.ExpectedActivation) {
		return q, foundation.Invalid
	}
	for _, key := range keys {
		// ignored: only key presence is checked.
		if _, ok := fields[key]; !ok {
			return q, foundation.Invalid
		}
	}
	if !strictPPObject(fields["monitoring"], monitoringSeriesFields[q.Op]) {
		return q, foundation.Invalid
	}
	var in MonitoringSeriesInput
	if strict(fields["monitoring"], &in) != nil || !access.ValidCompanyID(in.DeviceID) {
		return q, foundation.Invalid
	}
	q.Monitoring = &in
	return q, foundation.OK
}

func (s *Server) dispatchMonitoringSeries(
	ctx context.Context, uid uint32, q Request, owner string,
) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.monitoringSeries == nil || q.Monitoring == nil {
		r.Code = foundation.Unavailable
		return r
	}
	if subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		r.Code = foundation.Unauthenticated
		return r
	}
	s.reapSessionsFor(q)
	scope := capabilityScope(q, owner)
	var view MonitoringSeriesView
	code := s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code {
		return s.loadMonitoringSeriesView(ctx, q.Op, q.Profile, *q.Monitoring, &view)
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
		Authenticated: true, Monitoring: &view,
	}
	return r
}

func (s *Server) loadMonitoringSeriesView(
	ctx context.Context, op, company string, in MonitoringSeriesInput, out *MonitoringSeriesView,
) access.Code {
	switch op {
	case "monitoring.series":
		res, code := s.monitoringSeries.MonitoringSeries(ctx, company, monitoring.SeriesInput{
			DeviceID: in.DeviceID, Kind: in.Kind, Window: in.Window,
			Interface: in.Interface, FromUnix: in.FromUnix, ToUnix: in.ToUnix,
		})
		out.Series = &res
		return access.Code(code)
	case "monitoring.interfaces":
		res, code := s.monitoringSeries.MonitoringInterfaces(ctx, company, in.DeviceID)
		out.Interfaces = &res
		return access.Code(code)
	case "monitoring.availability":
		res, code := s.monitoringSeries.MonitoringAvailability(ctx, company, in.DeviceID)
		out.Availability = &res
		return access.Code(code)
	case "monitoring.ap-capacity":
		res, code := s.monitoringSeries.MonitoringAPCapacity(ctx, company, in.DeviceID, in.Window)
		out.APCapacity = &res
		return access.Code(code)
	case "monitoring.log-analysis":
		res, code := s.monitoringSeries.MonitoringLogAnalysis(ctx, company, in.DeviceID, in.Period)
		out.LogAnalysis = &res
		return access.Code(code)
	default:
		return access.Invalid
	}
}
