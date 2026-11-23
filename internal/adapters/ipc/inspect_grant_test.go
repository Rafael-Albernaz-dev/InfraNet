package ipc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

// The inspector login is session-only: it must neither add a remembered grant
// (32 logins would block the GUI with BUSY) nor forget the GUI's grant.
func TestInspectorLoginKeepsGUIRememberedGrant(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	ctx := context.Background()
	clientDir := filepath.Join(filepath.Dir(fx.runtimeDir), "client")
	gui := NewAccountClient(fx.runtimeDir, clientDir, uint32(os.Getuid()))
	if r := gui.Call(ctx, Request{
		Op: "access.login", Name: "tech", Password: "isolated-inspect-password", Remember: true,
	}); r.Code != foundation.OK {
		t.Fatalf("gui remembered login: %s", r.Code)
	}
	before := fx.grantCount(t)
	for i := 0; i < 3; i++ {
		if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
			t.Fatalf("inspector login %d: %s", i+1, code)
		}
	}
	if after := fx.grantCount(t); after != before {
		t.Fatalf("inspector login changed remembered grants: %d -> %d", before, after)
	}
	reopened := NewAccountClient(fx.runtimeDir, clientDir, uint32(os.Getuid()))
	if r := reopened.Call(ctx, Request{Op: "access.bootstrap"}); r.Code != foundation.OK || !r.Data.Authenticated {
		t.Fatalf("gui lost its remembered login after inspector login: %s", r.Code)
	}
}

func (f *inspectFixture) grantCount(t *testing.T) int {
	t.Helper()
	st, code := f.store.Read(context.Background())
	if code != access.OK {
		t.Fatalf("read state: %s", code)
	}
	return len(st.Grants)
}
