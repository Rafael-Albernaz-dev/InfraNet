package ipc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

// Item 5: Daemon vault seals/opens pseudonyms only with an authenticated session;
// no key file or separate ai-state directory is created in client state.
func TestAIDiagDaemonIPCRequiresSessionAndCreatesNoKeyFile(t *testing.T) {
	fx := newInspectFixture(t)
	v := vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{0x55}, 32), nil })
	AttachAIDiag(fx.server, fx.store.AIDiagStore(v), "/usr/bin/infradesktop")

	ctx := context.Background()
	// Unauthenticated client (no session) must be refused by the daemon.
	unauthClient := NewAccountClient(fx.runtimeDir, t.TempDir(), uint32(os.Getuid()))
	denied := unauthClient.Call(ctx, Request{
		Op:                 "aidiag.pseudonymize",
		ExpectedProfile:    fx.companyID,
		ExpectedActivation: fx.uiClient.activation,
		AIDiag:             &AIDiagInput{CompanyID: fx.companyID, Kind: string(aidiag.KindClient), Value: "joao.silva"},
	})
	if denied.Code != foundation.Unauthenticated {
		t.Fatalf("expected UNAUTHENTICATED without session, got %s", denied.Code)
	}

	// Authenticated client seals and opens pseudonyms through the daemon vault.
	sealed := fx.uiClient.Call(ctx, Request{
		Op:                 "aidiag.pseudonymize",
		ExpectedProfile:    fx.companyID,
		ExpectedActivation: fx.uiClient.activation,
		AIDiag:             &AIDiagInput{CompanyID: fx.companyID, Kind: string(aidiag.KindClient), Value: "joao.silva"},
	})
	if sealed.Code != foundation.OK || sealed.Data == nil || sealed.Data.AIDiag == nil || sealed.Data.AIDiag.Alias != "cliente-0001" {
		t.Fatalf("expected cliente-0001 from daemon vault, got code=%s data=%+v", sealed.Code, sealed.Data)
	}

	opened := fx.uiClient.Call(ctx, Request{
		Op:                 "aidiag.resolve",
		ExpectedProfile:    fx.companyID,
		ExpectedActivation: fx.uiClient.activation,
		AIDiag:             &AIDiagInput{CompanyID: fx.companyID, Alias: "cliente-0001"},
	})
	if opened.Code != foundation.OK || opened.Data == nil || opened.Data.AIDiag == nil ||
		!opened.Data.AIDiag.Found || opened.Data.AIDiag.Value != "joao.silva" {
		t.Fatalf("expected resolved joao.silva, got code=%s data=%+v", opened.Code, opened.Data)
	}

	// Verify no ai-vault.key or ai-state directory exists in client state.
	for _, forbidden := range []string{"ai-vault.key", "ai-state"} {
		if _, err := os.Lstat(filepath.Join(fx.uiClient.dir, forbidden)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s in client state directory", forbidden)
		}
	}

	// Unauthenticated resolve is refused by the daemon.
	deniedOpen := unauthClient.Call(ctx, Request{
		Op:                 "aidiag.resolve",
		ExpectedProfile:    fx.companyID,
		ExpectedActivation: fx.uiClient.activation,
		AIDiag:             &AIDiagInput{CompanyID: fx.companyID, Alias: "cliente-0001"},
	})
	if deniedOpen.Code != foundation.Unauthenticated {
		t.Fatalf("expected UNAUTHENTICATED on resolve without session, got %s", deniedOpen.Code)
	}
}

func TestCollectorAuditRestrictsDesktopActorAndOperations(t *testing.T) {
	fx := newInspectFixture(t)
	store := fx.store.AIDiagStore(nil)
	desktop, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	AttachAIDiag(fx.server, store, desktop)
	for _, user := range []string{"tech-a", "tech-b"} {
		rec := aidiag.AuditRecord{CompanyID: fx.companyID, UserName: user, Tools: []string{"ask"}, Question: "isolated"}
		if err := store.RecordQuery(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
	}
	q := Request{Op: "aidiag.list_queries", Profile: fx.companyID, User: "tech-a", Role: string(access.RoleTechnician),
		AIDiag: &AIDiagInput{CompanyID: fx.companyID, Limit: 10}}
	call := func() Response { return fx.uiClient.exchange(t.Context(), q) }
	got := call()
	if got.Code != foundation.OK || len(got.Data.AIDiag.Records) != 1 || got.Data.AIDiag.Records[0].UserName != q.User {
		t.Fatal("technician must see only own records", got.Code)
	}
	q.Role = string(access.RoleAdmin)
	if r := call(); r.Code != foundation.OK || len(r.Data.AIDiag.Records) != 2 {
		t.Fatal("administrator scope", r.Code)
	}
	q.Role = "unknown"
	if r := call(); r.Code != foundation.Invalid {
		t.Fatal("unknown role", r.Code)
	}
	q.Role = string(access.RoleAdmin)
	q.Session = "mixed"
	if r := call(); r.Code != foundation.Invalid {
		t.Fatal("mixed session and collector scope", r.Code)
	}
	q.Session = ""
	q.Op = "aidiag.list_aliases"
	q.AIDiag.Limit = 0
	if r := call(); r.Code != foundation.Invalid {
		t.Fatal("vault delegation", r.Code)
	}
	q.Op = "aidiag.list_queries"
	other := &Server{aiDesktop: "/usr/bin/false"}
	owner, err := processOwner(int32(os.Getpid()))
	if err != nil || other.desktopAuditPeer(owner) {
		t.Fatal("foreign executable accepted")
	}
}
