package ipc

import (
	"context"
	"path/filepath"
	"testing"

	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/foundation"
)

func TestInspectDBStatsUsesAuthorizedCompanyLocallyAndThroughRelay(t *testing.T) {
	f := newInspectFixture(t)
	ctx := context.Background()
	st := f.server.ensureInspect()
	st.mu.Lock()
	st.hooks.DBStats = f.store.InspectDBStats
	st.mu.Unlock()
	if _, code := f.inspector.DBStats(ctx); code != foundation.Unauthenticated {
		t.Fatalf("unauthenticated DBStats code = %s", code)
	}
	if code := f.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	stats, code := f.inspector.DBStats(ctx)
	if code != foundation.OK || stats.Tables["devices"].Rows < 1 {
		t.Fatalf("locally authorized DBStats code = %s", code)
	}
	state := filepath.Join(filepath.Dir(f.runtimeDir), "state")
	adminID, otherID := registerRelayTestMachines(t, ctx, f.store, security.Crypto{})
	f.server.AttachCollectorTransfer(state, f.store, vault.New(nil))
	if err := f.server.EnableCollectorRelay(state); err != nil {
		t.Fatal(err)
	}
	admin := relayTestConnection(t, f.runtimeDir, adminID)
	other := relayTestConnection(t, f.runtimeDir, otherID)
	login := relayTestCall(t, admin, Request{Op: "access.login", Name: "tech", Password: "isolated-inspect-password", Remember: true})
	resumed := relayTestCall(t, admin, Request{Op: "inspect.resume", Profile: f.companyID,
		Capability: relayCapabilityPlaceholder, Inspect: &InspectInput{Grant: login.Grant}})
	query := Request{Op: inspectDBStatsOp, Inspect: &InspectInput{}, Capability: relayCapabilityPlaceholder,
		Session: resumed.Session, Profile: resumed.Profile, Activation: resumed.Activation,
		ExpectedProfile: resumed.Profile, ExpectedActivation: resumed.Activation}
	relayed := relayTestCall(t, admin, query).InspectDBStats
	if relayed == nil || relayed.Tables["devices"].Rows != stats.Tables["devices"].Rows {
		t.Fatal("relay did not return the authenticated company's aggregate")
	}
	requireCollectorRelayCode(t, other, query, foundation.Denied)
}
