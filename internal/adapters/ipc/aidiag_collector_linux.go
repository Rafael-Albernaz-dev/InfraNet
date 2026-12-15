package ipc

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

// The vault always requires an independent local account session.
func CollectorAuditOperation(op string) bool {
	switch op {
	case "aidiag.record_query", "aidiag.list_queries", "aidiag.list_query_reads", "aidiag.allow_live_read":
		return true
	}
	return false
}

// Validate the live session on the existing pinned relay. Never forward
// questions to the collector or its session credentials to the PC daemon.
func (c *AccountClient) LocalCollectorAudit(ctx context.Context, remote *AccountClient, q Request) Response {
	if c.transport.relay != nil || remote.transport.relay == nil || !CollectorAuditOperation(q.Op) {
		return Response{Code: foundation.Denied}
	}
	active := remote.accountState()
	if code := auditSessionCode(active, q); code != foundation.OK {
		return Response{Code: code}
	}
	ctx, cancel := context.WithTimeout(ctx, Budget)
	defer cancel()
	stop := context.AfterFunc(active.ctx, cancel)
	defer stop()
	status := remote.exchangeScoped(ctx, active, Request{Op: "access.snapshot"})
	if status.Code != foundation.OK {
		return Response{Code: status.Code}
	}
	d := status.Data
	if d == nil || !d.Authenticated || d.CollectorAccess == nil || d.CollectorAccess.MustChangePassword {
		return Response{Code: foundation.Unauthenticated}
	}
	if d.Profile != q.ExpectedProfile || d.Activation != q.ExpectedActivation {
		return Response{Code: foundation.ProfileChanged}
	}
	result := c.exchange(ctx, Request{Op: q.Op, AIDiag: q.AIDiag, Profile: d.Profile, User: d.Name, Role: d.CollectorAccess.Role})
	if active.ctx.Err() != nil {
		return Response{Code: foundation.ProfileChanged}
	}
	return result
}

func collectorAuditEnvelope(q Request, fields map[string]json.RawMessage) bool {
	if !CollectorAuditOperation(q.Op) || !access.ValidCompanyID(q.Profile) || strings.TrimSpace(q.User) == "" {
		return false
	}
	if access.Role(q.Role) != access.RoleAdmin && access.Role(q.Role) != access.RoleTechnician {
		return false
	}
	keys := []string{"version", "request_id", "op", "capability", "contract_revision", "profile_id", "user", "role", "aidiag"}
	if len(fields) != len(keys) {
		return false
	}
	for _, key := range keys {
		if fields[key] == nil {
			return false
		}
	}
	return true
}

// peerOwner comes from SO_PEERCRED. A separate process must be the installed
// desktop inode, never merely a matching command line or executable name.
func (s *Server) desktopAuditPeer(owner string) bool {
	// ignored: processOwner checks the entire identity including the start time.
	raw, _, ok := strings.Cut(owner, ":")
	pid, err := strconv.ParseInt(raw, 10, 32)
	if !ok || err != nil || pid <= 0 {
		return false
	}
	current, err := processOwner(int32(pid))
	if err != nil || current != owner {
		return false
	}
	installed, err := os.Stat(s.aiDesktop)
	if err != nil {
		return false
	}
	peer, err := os.Stat("/proc/" + raw + "/exe")
	return err == nil && os.SameFile(installed, peer)
}

func (s *Server) executeCollectorAudit(ctx context.Context, q Request, owner string, out *AIDiagView) access.Code {
	if s.collector != nil || q.machineID != "" || !s.desktopAuditPeer(owner) || !CollectorAuditOperation(q.Op) {
		return access.Code(foundation.Denied)
	}
	in := q.AIDiag
	if rec := in.Record; rec != nil {
		if rec.CompanyID != q.Profile || rec.UserName != q.User || rec.UserRole != access.Role(q.Role) {
			return access.Changed
		}
	} else if in.CompanyID != q.Profile {
		return access.Changed
	}
	code := s.executeAIDiagAuditAndLimit(ctx, q, q.Profile, out)
	if access.Role(q.Role) == access.RoleTechnician {
		out.Records = slices.DeleteFunc(out.Records, func(r aidiag.AuditRecord) bool { return r.UserName != q.User })
	}
	return code
}

func auditSessionCode(active *accountCallState, q Request) foundation.Code {
	if active.query.session == "" || active.ctx.Err() != nil {
		return foundation.Unauthenticated
	}
	if active.query.profile != q.ExpectedProfile || active.query.activation != q.ExpectedActivation {
		return foundation.ProfileChanged
	}
	return foundation.OK
}
