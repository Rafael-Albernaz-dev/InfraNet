package ipc

import (
	"context"
	"infradesktop/internal/modules/access"
	"time"
)

type CollectorAccessView struct {
	Role               string                  `json:"role,omitempty"`
	Invite             string                  `json:"invite,omitempty"`
	InviteUntil        *time.Time              `json:"invite_until,omitempty"`
	Provisional        string                  `json:"provisional,omitempty"`
	MustChangePassword bool                    `json:"must_change_password,omitempty"`
	Users              []access.UserSummary    `json:"users,omitempty"`
	Machines           []access.MachineSummary `json:"machines,omitempty"`
}

func collectorAccessData(v access.View) *CollectorAccessView {
	if v.Role == "" && v.Invite == "" && v.Provisional == "" {
		return nil
	}
	out := &CollectorAccessView{
		Role: string(v.Role), Invite: v.Invite, Provisional: v.Provisional,
		MustChangePassword: v.MustChangePassword, Users: v.Users, Machines: v.Machines,
	}
	if !v.InviteUntil.IsZero() {
		out.InviteUntil = &v.InviteUntil
	}
	return out
}

func addCollectorAccessFields(op string, a map[string]bool) {
	switch op {
	case "access.collector-users":
	case "access.finish-provisional":
		a["password"] = true
	case "access.user-invite":
		a["name"], a["role"] = true, true
	case "access.invite-renew", "access.invite-cancel", "access.user-reset", "access.user-disable", "access.user-enable":
		a["user"] = true
	case "access.machine-revoke":
		a["machine"] = true
	default:
		return
	}
	a["session"], a["profile_id"], a["activation_id"] = true, true, true
}

func isCollectorAccessOperation(op string) bool {
	fields := map[string]bool{}
	addCollectorAccessFields(op, fields)
	return len(fields) != 0 || op == "access.invite-redeem"
}

func (s *Server) refreshCollectorAccess(ctx context.Context, op string) error {
	switch op {
	case "access.user-disable", "access.machine-revoke":
		s.collector.closeRevoked(ctx, s.account)
	case "access.user-invite", "access.invite-renew", "access.invite-cancel", "access.invite-redeem", "access.user-enable":
	default:
		return nil
	}
	return s.collector.syncKeys(ctx, s.account)
}
