package ipc

import (
	"context"
	"net"
	"path/filepath"
	"testing"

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
	requireCollectorRelayCode(t, other, resume, foundation.Unauthenticated)
	requireCollectorRelayCode(t, other, query, foundation.Denied)
	requireCollectorRelayCode(t, admin, Request{
		Op: "company.create", Name: "must never create", Operation: f.companyID,
		Session: status.Session, Profile: status.Profile, Activation: status.Activation,
	}, foundation.Denied)
}

func requireCollectorRelayCode(t *testing.T, conn *net.UnixConn, q Request, want foundation.Code) {
	t.Helper()
	q.Version, q.ContractRevision, q.RequestID = 1, ProductRevision, "collector-inspector-test"
	got, err := requestResponse(conn, conn, q)
	if err != nil || got.Code != want {
		t.Fatalf("%s = %s (%v), want %s", q.Op, got.Code, err, want)
	}
}
