package ipc

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/foundation"
)

func TestCollectorInspectorUsesDesktopGrantAndRejectsOtherMachineAndWrites(t *testing.T) {
	f := newInspectFixture(t)
	ctx := context.Background()
	state := filepath.Join(filepath.Dir(f.runtimeDir), "state")
	adminID, otherID := registerRelayTestMachines(t, ctx, f.store, security.Crypto{})
	f.server.AttachCollectorTransfer(state, f.store, vault.New(nil))
	if err := f.server.EnableCollectorRelay(state); err != nil {
		t.Fatal(err)
	}
	admin, other := relayTestConnection(t, f.runtimeDir, adminID), relayTestConnection(t, f.runtimeDir, otherID)

	st := f.server.ensureInspect()
	st.mu.Lock()
	st.errors["other-company-device"] = InspectDeviceError{Code: "fixture"}
	st.errors[f.companyID+"\x00"+f.concID] = InspectDeviceError{Code: "fixture-visible"}
	st.errors["other\x00outside"] = InspectDeviceError{Code: "fixture-hidden"}
	st.audit = []InspectAuditEntry{{Op: "fixture-other-company-op"}, {Op: "fixture-current-company-op", profile: f.companyID}}
	st.hooks.Conns = func() []InspectConn { return []InspectConn{{DeviceID: f.concID}, {DeviceID: "outside"}} }
	st.mu.Unlock()
	public := relayTestCall(t, admin, Request{
		Op: "inspect.status", Capability: relayCapabilityPlaceholder, Inspect: &InspectInput{},
	})
	if public.Inspect == nil || public.Inspect.Status == nil || public.Authenticated ||
		public.Profile != "" || public.Activation != "" || public.Inspect.Status.VaultAvailable ||
		len(public.Inspect.Errors) > 0 || len(public.Inspect.Audit) > 0 {
		t.Fatal("unauthenticated collector status exposed account diagnostics")
	}
	login := relayTestCall(t, admin, Request{
		Op: "access.login", Name: "tech", Password: "isolated-inspect-password", Remember: true,
	})
	resume := Request{
		Op: "inspect.resume", Inspect: &InspectInput{Grant: login.Grant},
		Capability: relayCapabilityPlaceholder, Profile: f.companyID,
	}
	status := relayTestCall(t, admin, resume)
	query := Request{
		Op: "inspect.status", Capability: relayCapabilityPlaceholder, Session: status.Session, Inspect: &InspectInput{},
	}
	got := relayTestCall(t, admin, query)
	if got.Inspect == nil || got.Inspect.Status == nil || !got.Authenticated || got.Profile != f.companyID {
		t.Fatalf("inspector did not follow remembered desktop company: %+v", got)
	}
	requireScopedCollectorDiagnostics(t, admin, got, query, f.concID)
	requireCollectorRelayCode(t, other, resume, foundation.Unauthenticated)
	requireCollectorRelayCode(t, other, query, foundation.Denied)
	requireCollectorRelayCode(t, admin, Request{
		Op: "company.create", Name: "must never create", Operation: f.companyID,
		Session: status.Session, Profile: status.Profile, Activation: status.Activation,
	}, foundation.Denied)
	query.Profile = f.companyID
	verifyCollectorSmokeWindow(t, f.server, admin, other, query, adminID)
}

func verifyCollectorSmokeWindow(t *testing.T, server *Server, admin, other *net.UnixConn, query Request, machine string) {
	t.Helper()
	query.Op = collectorSmokeOp
	public := query
	public.Session = ""
	requireCollectorRelayCode(t, admin, public, foundation.Denied)
	requireCollectorRelayCode(t, other, query, foundation.Denied)
	scope := collectorSmokeScope{machine: machine, company: query.Profile}
	server.collector.smoke.record(scope, SmokeSession, true)
	started := relayTestCall(t, admin, query).Inspect.CollectorSmoke
	if started == nil || len(started.Checks) != 0 || started.ExpiresAt.Sub(started.StartedAt) != 10*time.Minute {
		t.Fatal("smoke exposed activity before the authorized ten-minute window")
	}
	server.collector.smoke.record(collectorSmokeScope{machine: machine, company: "other-company"}, SmokeSession, true)
	server.collector.smoke.record(scope, SmokeSession, true)
	server.collector.smoke.record(scope, SmokePingAP, false)
	read := relayTestCall(t, admin, query).Inspect.CollectorSmoke
	if read == nil || !read.ExpiresAt.Equal(started.ExpiresAt) ||
		read.Checks[SmokeSession].Passed != 1 || read.Checks[SmokePingAP].Failed != 1 {
		t.Fatal("smoke lost scope, counts, or its fixed expiry")
	}
}

func requireScopedCollectorDiagnostics(t *testing.T, conn *net.UnixConn, status *Data, q Request, device string) {
	t.Helper()
	if len(status.Inspect.Errors) != 1 || status.Inspect.Errors[device].Code != "fixture-visible" {
		t.Fatal("collector status included errors outside the authorized company")
	}
	found := false
	for _, entry := range status.Inspect.Audit {
		if entry.Op == "fixture-other-company-op" {
			t.Fatal("collector status included another company's audit")
		}
		if entry.Op == "fixture-current-company-op" {
			found = true
		}
	}
	if !found {
		t.Fatal("invalid omission of the authorized company's audit")
	}
	q.Op = "inspect.conns"
	got := relayTestCall(t, conn, q)
	if got.Inspect == nil || len(got.Inspect.Conns) != 1 || got.Inspect.Conns[0].DeviceID != device {
		t.Fatal("collector connections included equipment from outside the authorized company")
	}
}

func requireCollectorRelayCode(t *testing.T, conn *net.UnixConn, q Request, want foundation.Code) {
	t.Helper()
	q.Version, q.ContractRevision, q.RequestID = 1, ProductRevision, "collector-inspector-test"
	got, err := requestResponse(conn, conn, q)
	if err != nil || got.Code != want {
		t.Fatalf("%s = %s (%v), want %s", q.Op, got.Code, err, want)
	}
}
