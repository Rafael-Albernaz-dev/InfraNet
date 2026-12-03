package ipc

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"strings"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type AtlasService interface {
	LinkAs(ctx context.Context, company, endpoint, invite, actor string) (atlassync.LinkStatus, equipment.Code)
	Unlink(ctx context.Context, company string) equipment.Code
	Status(ctx context.Context, company string) (atlassync.LinkStatus, equipment.Code)
}

type AtlasInput struct {
	Endpoint string `json:"endpoint,omitempty"`
	Invite   string `json:"invite,omitempty"`
}

type AtlasView struct {
	Status atlassync.LinkStatus `json:"status"`
}

var atlasFields = map[string][]string{
	"atlas.link":   {"endpoint", "invite"},
	"atlas.unlink": {},
	"atlas.status": {},
}

// ignored: only membership in atlasFields is needed.
func isAtlas(op string) bool { _, ok := atlasFields[op]; return ok }

func AttachAtlas(s *Server, svc AtlasService) { s.atlas = svc }

func validateAtlas(_ []byte, q Request, fields map[string]json.RawMessage) (Request, foundation.Code) {
	if q.ContractRevision != ProductRevision {
		return q, foundation.Version
	}
	if strings.TrimSpace(q.Session) == "" {
		return q, foundation.Unauthenticated
	}
	if !hasAtlasEnvelope(q, fields) || !strictPPObject(fields["atlas"], atlasFields[q.Op]) {
		return q, foundation.Invalid
	}
	var in AtlasInput
	if strict(fields["atlas"], &in) != nil || !validAtlasInput(q.Op, in) {
		return q, foundation.Invalid
	}
	q.Atlas = &in
	return q, foundation.OK
}

func hasAtlasEnvelope(q Request, fields map[string]json.RawMessage) bool {
	keys := []string{
		"version", "request_id", "op", "capability", "contract_revision", "session",
		"profile_id", "activation_id", "expected_profile", "expected_activation", "atlas",
	}
	if len(fields) != len(keys) || q.Atlas == nil ||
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

func validAtlasInput(op string, in AtlasInput) bool {
	if op != "atlas.link" {
		return true
	}
	if len(in.Endpoint) == 0 || len(in.Endpoint) > 512 || len(in.Invite) == 0 || len(in.Invite) > 512 {
		return false
	}
	// ignored: only endpoint validity is required here.
	_, ok := atlassync.ValidateEndpoint(in.Endpoint)
	return ok
}

func (s *Server) dispatchAtlas(ctx context.Context, uid uint32, q Request, owner string) Response {
	r := Response{Version: 1, RequestID: q.RequestID, Code: foundation.Invalid}
	if s.atlas == nil || q.Atlas == nil {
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
	var view AtlasView
	var code access.Code
	if q.Op == "atlas.status" {
		scope.ReadOnly = true
		code = s.account.WithAuthorization(ctx, uid, scope, func(uint64) access.Code {
			return s.executeAtlasOp(ctx, q, "", &view)
		})
	} else {
		var actor string
		actor, code = s.account.AuthorizeAdminSession(ctx, uid, scope)
		if code == access.OK {
			code = s.executeAtlasOp(ctx, q, actor, &view)
		}
	}
	q.Atlas.Invite = ""
	r.Code = foundation.Code(code)
	if code != access.OK {
		return r
	}
	r.Data = &Data{
		ContractRevision: ProductRevision, ProductVersion: ProductVersion,
		Instance: s.identity.Instance, Profile: q.Profile, Activation: q.Activation,
		Authenticated: true, Atlas: &view,
	}
	return r
}

func (s *Server) executeAtlasOp(ctx context.Context, q Request, actor string, out *AtlasView) access.Code {
	switch q.Op {
	case "atlas.link":
		st, code := s.atlas.LinkAs(ctx, q.Profile, q.Atlas.Endpoint, q.Atlas.Invite, actor)
		if code != equipment.OK {
			return code
		}
		out.Status = st
		return access.OK
	case "atlas.unlink":
		code := s.atlas.Unlink(ctx, q.Profile)
		if code != equipment.OK {
			return code
		}
		out.Status = atlassync.LinkStatus{Linked: false, State: "NAO_VINCULADO"}
		return access.OK
	case "atlas.status":
		st, code := s.atlas.Status(ctx, q.Profile)
		if code != equipment.OK {
			return code
		}
		out.Status = st
		return access.OK
	default:
		return access.Invalid
	}
}

func (c *Client) AtlasCall(ctx context.Context, q Request) Response {
	return c.exchange(ctx, q)
}
