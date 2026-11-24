package storage

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

func TestEnlaceMACRefusedCredentialStaysBlockedAfterStoreReopens(t *testing.T) {
	f, remote := macEnlaceRoundFixture(t, equipment.RadioCodeRemoteAuthFailed)
	f.round()
	dir := f.j.st.dir
	if err := f.j.st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.j.st, f.service.Store = reopened, reopened
	f.round()
	assertNoMACEnlaceLink(t, f, remote)
	events, total, code := reopened.ListEvents(context.Background(), companyX, equipment.EventQuery{
		DeviceID: f.aps[0], Kind: equipment.EventCPEAuthRefused,
	})
	if code != equipment.OK || total != 1 || events[0].Subject != "Senha recusada" {
		t.Fatal("missing or duplicate refusal event", code, total)
	}
}

func TestEnlaceMACThirdNetworkFailureWaitsForDailyBudget(t *testing.T) {
	f, remote := macEnlaceRoundFixture(t, equipment.RadioCodeConnectFailed)
	for i := 0; i < 3; i++ {
		f.round()
	}
	if got := remote.probes.Load(); got != 2 {
		t.Fatalf("expected two connection attempts within 24 h, got %d", got)
	}
	ctx := context.Background()
	var count int
	const query = "SELECT count(*) FROM enlace_mac_attempts WHERE wlan_mac=? AND result_code=?"
	if err := f.j.st.unit.QueryRowContext(ctx, query, remote.wlan, equipment.RadioCodeConnectFailed).Scan(&count); err != nil || count != 2 {
		t.Fatalf("missing recorded network failures: count=%d err=%v", count, err)
	}
}

func TestEnlaceMACCredentialRevisionAllowsOneNewAttemptAfterRefusal(t *testing.T) {
	f, remote := macEnlaceRoundFixture(t, equipment.RadioCodeRemoteAuthFailed)
	f.round()
	rotateMACFixtureCredential(t, f)
	f.round()
	f.round()
	if got := remote.probes.Load(); got != 2 {
		t.Fatalf("expected one new attempt after a credential revision, got %d total", got)
	}
}

func rotateMACFixtureCredential(t *testing.T, f *enlaceFixture) {
	t.Helper()
	ctx := context.Background()
	if code := f.j.st.UpdateEquipment(ctx, companyX, func(state *equipment.State) equipment.Code {
		cr := &state.Credentials[0]
		revision := cr.Metadata.Revision + 1
		envelope, wrapped, code := f.service.Vault.Seal(state.Installation, state.Company, cr.Metadata.ID,
			revision, "rotated-synthetic", state.WrappedKey)
		if code != equipment.OK {
			return code
		}
		cr.Metadata.Revision, cr.Envelope, state.WrappedKey = revision, envelope, wrapped
		f.target.Credential.Metadata.Revision = revision
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	f.publish(t, append([]equipment.PPRow(nil), f.observation.Rows...))
	savedCPEBindFixture(t, f)
}

func TestEnlaceMACRoundPrunesOnlyAttemptHistoryOlderThanSevenDays(t *testing.T) {
	f, remote := macEnlaceRoundFixture(t, equipment.RadioCodeRemoteAuthFailed)
	f.round()
	ctx := context.Background()
	now := f.service.Now()
	seedMACAttempt(t, f, now.Add(-8*24*time.Hour))
	seedMACAttempt(t, f, now.Add(-6*24*time.Hour))
	// An old refusal must still block the current credential after history expires.
	if _, err := f.j.st.unit.ExecContext(ctx, "UPDATE enlace_mac_attempts SET attempted_at=? WHERE result_code=?",
		now.Add(-8*24*time.Hour).UnixNano(), equipment.RadioCodeRemoteAuthFailed); err != nil {
		t.Fatal(err)
	}
	f.round()
	var remaining int
	if err := f.j.st.unit.QueryRowContext(ctx, "SELECT count(*) FROM enlace_mac_attempts").Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("expected only the recent attempt to remain: count=%d err=%v", remaining, err)
	}
	assertNoMACEnlaceLink(t, f, remote)
}

func seedMACAttempt(t *testing.T, f *enlaceFixture, at time.Time) {
	t.Helper()
	if _, err := f.j.st.unit.Exec("INSERT INTO enlace_mac_attempts VALUES(?,?,?,?,?)",
		uuid.NewString(), "02:00:00:00:00:42", at.UnixNano(), equipment.OK, 1); err != nil {
		t.Fatal(err)
	}
}
