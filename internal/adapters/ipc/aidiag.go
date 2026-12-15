package ipc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"strings"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

// AIDiagStore is the local-daemon persistence and vault port for AI diagnostics.
type AIDiagStore interface {
	aidiag.PseudonymStore
	aidiag.AuditStore
	aidiag.LiveRateLimiter
}

type AIDiagInput struct {
	CompanyID  string              `json:"company_id,omitempty"`
	Kind       string              `json:"kind,omitempty"`
	Value      string              `json:"value,omitempty"`
	Alias      string              `json:"alias,omitempty"`
	QueryID    string              `json:"query_id,omitempty"`
	DeviceID   string              `json:"device_id,omitempty"`
	Limit      int                 `json:"limit,omitempty"`
	PerDevice  int                 `json:"per_device,omitempty"`
	PerCompany int                 `json:"per_company,omitempty"`
	WindowNS   int64               `json:"window_ns,omitempty"`
	Record     *aidiag.AuditRecord `json:"record,omitempty"`
}

type AIDiagView struct {
	Alias    string               `json:"alias,omitempty"`
	Value    string               `json:"value,omitempty"`
	Found    bool                 `json:"found,omitempty"`
	Aliases  map[string]string    `json:"aliases,omitempty"`
	Records  []aidiag.AuditRecord `json:"records,omitempty"`
	Allowed  bool                 `json:"allowed,omitempty"`
	Reason   string               `json:"reason,omitempty"`
	UserName string               `json:"user_name,omitempty"`
	UserRole string               `json:"user_role,omitempty"`
	Company  string               `json:"company_id,omitempty"`
}

var aiDiagFields = map[string][]string{
	"aidiag.pseudonymize":     {"company_id", "kind", "value"},
	"aidiag.resolve":          {"company_id", "alias"},
	"aidiag.list_aliases":     {"company_id"},
	"aidiag.record_query":     {"record"},
	"aidiag.list_queries":     {"company_id", "limit"},
	"aidiag.list_query_reads": {"company_id", "query_id"},
	"aidiag.allow_live_read":  {"company_id", "device_id", "per_device", "per_company", "window_ns"},
	"aidiag.session":          {},
}

// ignored: only membership in aiDiagFields is needed.
func isAIDiag(op string) bool { _, ok := aiDiagFields[op]; return ok }

func AttachAIDiag(s *Server, store AIDiagStore, desktop string) {
	s.aiDiag = store
	s.aiDesktop = desktop
}

func validateAIDiag(_ []byte, q Request, fields map[string]json.RawMessage) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	if q.User != "" {
		if !collectorAuditEnvelope(q, fields) {
			return q, foundation.Invalid
		}
	} else if strings.TrimSpace(q.Session) == "" {
		return q, foundation.Unauthenticated
	} else if !hasAIDiagEnvelope(q, fields) {
		return q, foundation.Invalid
	}
	if !strictPPObject(fields["aidiag"], aiDiagFields[q.Op]) {
		return q, foundation.Invalid
	}
	var in AIDiagInput
	if strict(fields["aidiag"], &in) != nil || !validAIDiagBounds(in) {
		return q, foundation.Invalid
	}
	q.AIDiag = &in
	return q, foundation.OK
}

func hasAIDiagEnvelope(q Request, fields map[string]json.RawMessage) bool {
	keys := []string{
		"version", "request_id", "op", "capability", "contract_revision", "session",
		"profile_id", "activation_id", "expected_profile", "expected_activation", "aidiag",
	}
	if len(fields) != len(keys) || q.AIDiag == nil ||
		!access.ValidCompanyID(q.ExpectedProfile) || !validID(q.ExpectedActivation) {
		return false
	}
	for _, key := range keys {
		// ignored: only field presence is checked here.
		if _, ok := fields[key]; !ok {
			return false
		}
	}
	return true
}

func validAIDiagBounds(in AIDiagInput) bool {
	return in.Limit >= 0 && in.Limit <= 500 && in.PerDevice >= 0 && in.PerCompany >= 0 && in.WindowNS >= 0
}

func (s *Server) dispatchAIDiag(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.aiDiag == nil || q.AIDiag == nil {
		r.Code = foundation.Unavailable
		return r
	}
	if subtle.ConstantTimeCompare([]byte(q.Capability), []byte(s.capability)) != 1 {
		r.Code = foundation.Unauthenticated
		return r
	}
	s.reapSessions()
	scope := access.Command{
		Session: q.Session, Owner: owner, Profile: q.Profile, Activation: q.Activation,
		ExpectedProfile: q.ExpectedProfile, ExpectedActivation: q.ExpectedActivation,
	}
	var view AIDiagView
	var code access.Code
	if q.User != "" {
		code = s.executeCollectorAudit(ctx, q, owner, &view)
	} else {
		code = s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code {
			return s.executeAIDiagOp(ctx, q, &view)
		})
	}
	r.Code = foundation.Code(code)
	if code != access.OK {
		return r
	}
	r.Data = &Data{
		ContractRevision: ProductRevision, ProductVersion: ProductVersion,
		Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
		Authenticated: true, AIDiag: &view,
	}
	return r
}

func (s *Server) executeAIDiagOp(ctx context.Context, q Request, out *AIDiagView) access.Code {
	in := q.AIDiag
	companyID := strings.TrimSpace(in.CompanyID)
	if companyID == "" {
		companyID = q.Profile
	}
	switch q.Op {
	case "aidiag.pseudonymize":
		alias, err := s.aiDiag.LookupOrCreate(ctx, companyID, aidiag.EntityKind(in.Kind), in.Value)
		if err != nil {
			return access.Unavailable
		}
		out.Alias = alias
		return access.OK
	case "aidiag.resolve":
		val, found, err := s.aiDiag.Resolve(ctx, companyID, in.Alias)
		if err != nil {
			return access.Unavailable
		}
		out.Value, out.Found = val, found
		return access.OK
	case "aidiag.list_aliases":
		aliases, err := s.aiDiag.ListCompanyAliases(ctx, companyID)
		if err != nil {
			return access.Unavailable
		}
		out.Aliases = aliases
		return access.OK
	default:
		return s.executeAIDiagAuditAndLimit(ctx, q, companyID, out)
	}
}

func (s *Server) executeAIDiagAuditAndLimit(
	ctx context.Context, q Request, companyID string, out *AIDiagView,
) access.Code {
	in := q.AIDiag
	switch q.Op {
	case "aidiag.record_query":
		if in.Record == nil {
			return access.Invalid
		}
		rec := *in.Record
		if rec.CompanyID == "" {
			rec.CompanyID = companyID
		}
		if err := s.aiDiag.RecordQuery(ctx, rec); err != nil {
			return access.Unavailable
		}
		return access.OK
	case "aidiag.list_queries":
		recs, err := s.aiDiag.ListQueries(ctx, companyID, in.Limit)
		if err != nil {
			return access.Unavailable
		}
		out.Records = recs
		return access.OK
	case "aidiag.list_query_reads":
		recs, err := s.aiDiag.ListQueryReads(ctx, companyID, in.QueryID)
		if err != nil {
			return access.Unavailable
		}
		out.Records = recs
		return access.OK
	case "aidiag.allow_live_read":
		cfg := aidiag.RateLimitConfig{
			PerDevicePerMinute:  in.PerDevice,
			PerCompanyPerMinute: in.PerCompany,
			Window:              time.Duration(in.WindowNS),
		}
		allowed, reason, err := s.aiDiag.AllowLiveRead(ctx, companyID, in.DeviceID, cfg, time.Now().UTC())
		if err != nil {
			return access.Unavailable
		}
		out.Allowed, out.Reason = allowed, reason
		return access.OK
	case "aidiag.session":
		out.Company = q.Profile
		out.UserRole = string(access.RoleAdmin)
		if s.inspect != nil && s.inspect.hooks.AccountName != nil {
			out.UserName = s.inspect.hooks.AccountName(ctx)
		}
		return access.OK
	default:
		return access.Invalid
	}
}

// AIDiagCall executes an authenticated aidiag.* IPC call against the local daemon.
func (c *InspectClient) AIDiagCall(ctx context.Context, op string, in *AIDiagInput) (*AIDiagView, foundation.Code) {
	if in == nil {
		in = &AIDiagInput{}
	}
	r := c.authCall(ctx, Request{Op: op, AIDiag: in})
	if r.Code != foundation.OK || r.Data == nil || r.Data.AIDiag == nil {
		if r.Code == foundation.OK {
			return nil, foundation.Unavailable
		}
		return nil, r.Code
	}
	return r.Data.AIDiag, foundation.OK
}
