package ipc

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"os"
	"testing"
)

func TestInspectorConfigReadDoesNotRepeatOnProfileChanged(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	ctx := context.Background()

	mustInspectorLogin(t, fx.inspector)
	secondCompanyID := mustCreateCompany(t, fx.uiClient, "ISP Second")
	mustSelectCompany(t, fx.uiClient, secondCompanyID)
	secondConcID := fx.enrollAndPinDevice(t, "Concentrador-Teste", "127.0.0.1", equipment.RoleConcentrator)
	mustSelectCompany(t, fx.uiClient, fx.companyID)

	mustInspectorLogin(t, fx.inspector)
	mustSelectCompany(t, fx.uiClient, secondCompanyID)

	cli := NewInspectClient(fx.runtimeDir, fx.sessionDir, "", uint32(os.Getuid()))
	report, code := cli.Read(ctx, "Concentrador-Teste", "config", false)
	if code != foundation.ProfileChanged || report == nil || report.Reason != "empresa ativa mudou, rode de novo" {
		t.Fatalf("expected PROFILE_CHANGED with retry prompt, got code=%s report=%+v", code, report)
	}
	assertSavedConfigCount(t, fx.uiClient, secondConcID, 0)

	report2, code2 := cli.Read(ctx, "Concentrador-Teste", "config", false)
	if code2 != foundation.OK || report2 == nil || report2.Code != string(foundation.OK) || report2.Counts["versions"] != 1 {
		t.Fatalf("expected rerun to save 1 version in new active company, got code=%s report=%+v", code2, report2)
	}
	assertSavedConfigCount(t, fx.uiClient, secondConcID, 1)
	mustSelectCompany(t, fx.uiClient, fx.companyID)
	assertSavedConfigCount(t, fx.uiClient, fx.concID, 0)
}

func mustInspectorLogin(t *testing.T, inspector *InspectClient) {
	t.Helper()
	if code := inspector.Login(context.Background(), "isolated-inspect-password"); code != foundation.OK {
		t.Fatalf("inspector login: %s", code)
	}
}

func mustCreateCompany(t *testing.T, client *AccountClient, name string) string {
	t.Helper()
	cr := client.Call(context.Background(), Request{Op: "company.create", Name: name})
	if cr.Code != foundation.OK || cr.Data == nil || len(cr.Data.Companies) == 0 {
		t.Fatalf("create company %s: %+v", name, cr)
	}
	return cr.Data.Companies[len(cr.Data.Companies)-1].ID
}

func mustSelectCompany(t *testing.T, client *AccountClient, companyID string) {
	t.Helper()
	if r := client.Call(context.Background(), Request{Op: "company.select", Name: companyID}); r.Code != foundation.OK {
		t.Fatalf("select company %s: %s", companyID, r.Code)
	}
}

func TestInspectorDirectConfigSaveDoesNotRepeatOnProfileChanged(t *testing.T) {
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
	if code := cli.ensureAuth(ctx); code != foundation.OK {
		t.Fatalf("ensureAuth: %s", code)
	}
	report := &InspectReadReport{DeviceID: fx.concID, Scope: "config", Counts: map[string]int{}}
	code := cli.executeInspectConfigRead(ctx, fx.findTestDevice(t, fx.concID), report)
	if code != foundation.ProfileChanged || report.Reason != "empresa ativa mudou, rode de novo" {
		t.Fatalf("expected direct config save not to repeat, got code=%s report=%+v", code, report)
	}
	assertSavedConfigCount(t, fx.uiClient, fx.concID, 0)
}

func TestInspectorStatusMatchesLogoutInvalidation(t *testing.T) {
	t.Parallel()
	fx := newInspectFixture(t)
	ctx := context.Background()

	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatalf("inspector login: %s", code)
	}
	if r := fx.uiClient.Call(ctx, Request{Op: "access.logout"}); r.Code != foundation.OK {
		t.Fatalf("gui logout: %s", r.Code)
	}

	cli := NewInspectClient(fx.runtimeDir, fx.sessionDir, "", uint32(os.Getuid()))
	st, code := cli.Status(ctx)
	if code != foundation.OK || st.Authenticated {
		t.Fatalf("expected authenticated=false after gui logout, got %+v (%s)", st, code)
	}
	_, devCode := cli.Devices(ctx, "", "", false)
	if st.Authenticated != (devCode == foundation.OK) {
		t.Fatalf("status authenticated=%v but devices returned %s", st.Authenticated, devCode)
	}
}

func (f *inspectFixture) findTestDevice(t *testing.T, deviceID string) equipment.Device {
	t.Helper()
	r := f.uiClient.Call(context.Background(), Request{
		Op: "inventory.get", ExpectedProfile: f.uiClient.profile, ExpectedActivation: f.uiClient.activation,
		Equipment: &EquipmentInput{ID: deviceID},
	})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Equipment == nil || r.Data.Equipment.Device == nil {
		t.Fatalf("inventory.get %s: %+v", deviceID, r)
	}
	return *r.Data.Equipment.Device
}

func assertSavedConfigCount(t *testing.T, client *AccountClient, deviceID string, want int) {
	t.Helper()
	in := inspectConfigInput(deviceID)
	r := client.Call(context.Background(), Request{
		Op: "config.list", ExpectedProfile: client.profile, ExpectedActivation: client.activation,
		Config: &in,
	})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Config == nil {
		t.Fatalf("config.list %s: %+v", deviceID, r)
	}
	if len(r.Data.Config.Versions) != want {
		t.Fatalf("device %s config versions=%d want=%d", deviceID, len(r.Data.Config.Versions), want)
	}
}
