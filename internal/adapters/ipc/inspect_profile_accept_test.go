package ipc

import (
	"context"
	"os"
	"testing"

	"infradesktop/internal/modules/foundation"
)

// Aceite L-RADIO-FIX (Claude, 18/11): reabrir o app troca a ativação
// (company.select); o inspetor já logado segue consultando sem novo login.
func TestAceiteInspectorFollowsGUIActivationChange(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatalf("inspector login: %s", code)
	}
	if r := fx.uiClient.Call(ctx, Request{Op: "company.select", Name: fx.companyID}); r.Code != foundation.OK {
		t.Fatalf("gui company.select: %s", r.Code)
	}
	for i := 0; i < 2; i++ {
		cli := NewInspectClient(fx.runtimeDir, fx.sessionDir, "", uint32(os.Getuid()))
		devs, code := cli.Devices(ctx, "", "", false)
		if code != foundation.OK || len(devs) != 2 {
			t.Fatalf("devices after activation change (call %d): %d (%s)", i+1, len(devs), code)
		}
	}
}

// Aceite L-RADIO-FIX: status coerente com o que a próxima consulta consegue.
func TestAceiteInspectorStatusMatchesUsableSession(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatalf("inspector login: %s", code)
	}
	if r := fx.uiClient.Call(ctx, Request{Op: "company.select", Name: fx.companyID}); r.Code != foundation.OK {
		t.Fatalf("gui company.select: %s", r.Code)
	}
	cli := NewInspectClient(fx.runtimeDir, fx.sessionDir, "", uint32(os.Getuid()))
	st, code := cli.Status(ctx)
	if code != foundation.OK || st.CompanyID != fx.companyID {
		t.Fatalf("status: %+v (%s)", st, code)
	}
	_, devCode := cli.Devices(ctx, "", "", false)
	if st.Authenticated != (devCode == foundation.OK) {
		t.Fatalf("status authenticated=%v but devices returned %s", st.Authenticated, devCode)
	}
}
