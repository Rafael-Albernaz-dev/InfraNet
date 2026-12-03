package ipc

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

func TestCollectorRevocationClosesOnlyTheRevokedRelay(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	dirs := makeAccountIntegrationDirs(t, root)
	store, err := storage.OpenCollector(dirs["state"])
	if err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	crypto := security.Crypto{}
	svc := access.New(store, crypto, time.Now, uid, "test-activation")
	const secret = "synthetic collector test password"
	if _, code := svc.Handle(ctx, uid, access.Command{Op: "access.register", Name: "fixture", Password: secret}); code != access.OK {
		t.Fatal(code)
	}
	adminID, revokedID := registerRelayTestMachines(t, ctx, store, crypto)
	server, err := ListenAccess(dirs["runtime"], uid, svc, foundation.Status{Instance: "instance"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	server.AttachCollectorTransfer(dirs["state"], store, vault.New(nil))
	if err = server.EnableCollectorRelay(dirs["state"]); err != nil {
		server.Close()
		t.Fatal(err)
	}
	defer server.Close()
	admin, revoked := relayTestConnection(t, dirs["runtime"], adminID), relayTestConnection(t, dirs["runtime"], revokedID)
	login := Request{Op: "access.login", Name: "fixture", Password: secret}
	adminAccount := relayTestCall(t, admin, login)
	relayTestCall(t, revoked, login)
	scope := Request{Session: adminAccount.Session, Activation: adminAccount.Activation, Profile: adminAccount.Profile}
	q := scope
	q.Op, q.Machine = "access.machine-revoke", revokedID
	relayTestCall(t, admin, q)
	if err := revoked.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(revoked); !errors.Is(err, io.EOF) {
		t.Fatalf("revocation failed to close already connected relay: %v", err)
	}
	q = scope
	q.Op = "access.snapshot"
	relayTestCall(t, admin, q)
	assertRevokedKey(t, dirs["state"], revokedID)
}

func registerRelayTestMachines(t *testing.T, ctx context.Context, store *storage.Store, crypto security.Crypto) (string, string) {
	t.Helper()
	ids := []string{strings.Repeat("a", 64), strings.Repeat("b", 64)}
	machines := make([]access.Machine, 0, len(ids))
	for _, id := range ids {
		pub, code := crypto.InvitationKey(id)
		if code != access.OK {
			t.Fatal(code)
		}
		machines = append(machines, access.Machine{ID: id, Key: pub, Name: "fixture " + id[:1]})
	}
	if code := store.Update(ctx, func(st *access.State) access.Code {
		st.Machines = machines
		return access.OK
	}); code != access.OK {
		t.Fatal(code)
	}
	return ids[0], ids[1]
}

func relayTestConnection(t *testing.T, runtime, id string) *net.UnixConn {
	t.Helper()
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: filepath.Join(runtime, relaySocket), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err = writeFrameLimit(conn, relayHello{Machine: id}, 128); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestCollectorRelayReportsMachineCapacityWithoutBlockingAnotherMachine(t *testing.T) {
	j := newPPJourney(t)
	collectorClientForPPJourney(t, j)
	runtime := filepath.Join(j.root, "runtime")
	admin, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	for range collectorRelaysPerMachine - 1 {
		if got := relayAdmissionCode(t, relayTestConnection(t, runtime, admin)); got != foundation.OK {
			t.Fatalf("refused connection below the machine limit: %s", got)
		}
	}
	if got := relayAdmissionCode(t, relayTestConnection(t, runtime, admin)); got != CollectorRelayLimit {
		t.Fatalf("expected explicit capacity rejection, got %s", got)
	}
	if got := relayAdmissionCode(t, relayTestConnection(t, runtime, other)); got != foundation.OK {
		t.Fatalf("one machine consumed another machine's allowance: %s", got)
	}
}

func relayAdmissionCode(t *testing.T, conn *net.UnixConn) foundation.Code {
	t.Helper()
	if err := conn.SetDeadline(time.Now().Add(Budget)); err != nil {
		t.Fatal(err)
	}
	response, err := requestResponse(conn, conn, Request{Version: 1, RequestID: "ready", Op: relayReadyOp})
	if err != nil {
		t.Fatal(err)
	}
	return response.Code
}

func relayTestCall(t *testing.T, conn *net.UnixConn, q Request) *Data {
	t.Helper()
	q.Version, q.ContractRevision, q.RequestID = 1, ProductRevision, "fixture"
	if err := conn.SetDeadline(time.Now().Add(Budget)); err != nil {
		t.Fatal(err)
	}
	result, err := requestResponse(conn, conn, q)
	if err != nil || result.Code != foundation.OK || result.Data == nil {
		t.Fatalf("%s: %v %s", q.Op, err, result.Code)
	}
	return result.Data
}

func assertRevokedKey(t *testing.T, dir, id string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, collectorKeyFile))
	if err != nil || strings.Contains(string(body), id) {
		t.Fatal("revoked key remained in the generated key file", err)
	}
}

func TestCollectorRelayAllowsHealthOnlyOnNormalHello(t *testing.T) {
	if relayOperationAllowed(relayHello{Bootstrap: true}, "collector.health") {
		t.Fatal("collector.health must be denied during bootstrap hello")
	}
	if relayOperationAllowed(relayHello{Invite: true}, "collector.health") {
		t.Fatal("collector.health must be denied during invite hello")
	}
	if !relayOperationAllowed(relayHello{}, "collector.health") {
		t.Fatal("collector.health must be allowed on normal relay hello")
	}
	ctx := context.Background()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	dirs := makeAccountIntegrationDirs(t, root)
	store, err := storage.OpenCollector(dirs["state"])
	if err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	crypto := security.Crypto{}
	svc := access.New(store, crypto, time.Now, uid, "test-activation")
	const secret = "synthetic collector test password"
	if _, code := svc.Handle(ctx, uid, access.Command{Op: "access.register", Name: "fixture", Password: secret}); code != access.OK {
		t.Fatal(code)
	}
	adminID, _ := registerRelayTestMachines(t, ctx, store, crypto)
	server, err := ListenAccess(dirs["runtime"], uid, svc, foundation.Status{Instance: "instance"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	server.AttachCollectorTransfer(dirs["state"], store, vault.New(nil))
	if err = server.EnableCollectorRelay(dirs["state"]); err != nil {
		server.Close()
		t.Fatal(err)
	}
	defer server.Close()
	admin := relayTestConnection(t, dirs["runtime"], adminID)
	account := relayTestCall(t, admin, Request{Op: "access.login", Name: "fixture", Password: secret})
	companyID := "11111111-1111-4111-8111-111111111111"
	relayTestCall(t, admin, Request{
		Op:         "company.create",
		Name:       "Empresa Teste",
		Operation:  companyID,
		Session:    account.Session,
		Activation: account.Activation,
		Profile:    account.Profile,
	})
	selected := relayTestCall(t, admin, Request{
		Op:         "company.select",
		Name:       companyID,
		Session:    account.Session,
		Activation: account.Activation,
		Profile:    account.Profile,
	})
	res := relayTestCall(t, admin, Request{
		Op:         "collector.health",
		Session:    account.Session,
		Activation: selected.Activation,
		Profile:    selected.Profile,
		Collector:  &CollectorInput{},
	})
	if res.Collector == nil || res.Collector.Health == nil || res.Collector.Health.MeasuredAt == "" {
		t.Fatalf("expected collector health payload over relay, got %#v", res.Collector)
	}
}
