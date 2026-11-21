package presentation

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
)

func TestExportDeviceLogWritesFilteredMaskedText(t *testing.T) {
	r := newOperationalRig(t)
	r.enrollDevice()
	r.acceptTrustWithoutPassword()
	if code := r.st.UpdateEquipment(r.ctx, r.profile, func(state *equipment.State) equipment.Code {
		state.Devices[0].Role = equipment.RoleConcentrator
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	ipc.AttachDeviceLog(r.server, r.st, nil)
	target, code := r.st.ReadPPTarget(r.ctx, r.profile, r.device.ID, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	now := time.Now().UTC().Truncate(time.Second)
	saveCatalogCode := r.st.SavePPPCatalog(r.ctx, r.profile, target.Device, target.Credential.Metadata.Revision,
		&equipment.PPReadResult{
			Scope: equipment.PPPCatalogScope,
			Ended: equipment.PPTime(now),
			Rows: []equipment.PPReadRow{
				{Entry: &equipment.PPPEntry{Kind: "secret", Name: "cliente-0042", Service: "pppoe"}},
			},
		})
	if saveCatalogCode != equipment.OK {
		t.Fatal(saveCatalogCode)
	}
	dlog := equipment.DeviceLog{
		Lines: []equipment.LogLine{
			{ID: 1, At: now.Add(-10 * time.Minute), Topics: "system,info",
				Message: `ppp secret <cliente-0081> added by script:erp_login_local (comment="SGP:FULANO DE TAL" name=cliente-0081 profile=PLANO-ID3)`},
			{ID: 2, At: now.Add(-5 * time.Minute), Topics: "wireless,warning",
				Message: "02:00:5E:00:00:21@wlan1: disconnected, extensive data loss"},
			{ID: 3, At: now.Add(-2 * time.Minute), Topics: "script,error",
				Message: "script error: username=cliente-0042&acao=retry"},
		},
		MaxID: 3,
	}
	if c := r.st.SaveDeviceLog(r.ctx, r.profile, target, dlog); c != equipment.OK {
		t.Fatal(c)
	}
	dest := filepath.Join(r.root, "log-export.txt")
	r.app.saveDialog = func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return dest, nil
	}
	outCode := r.app.ExportDeviceLog(r.profile, r.activation, equipment.LogInput{
		DeviceID: r.device.ID,
		Period:   equipment.LogPeriod24h,
	})
	if outCode != "OK" {
		t.Fatalf("ExportDeviceLog failed: %s", outCode)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	for _, leak := range []string{"cliente-0081", "cliente-0042", "FULANO", "02:00:5E:00:00:21"} {
		if strings.Contains(content, leak) {
			t.Fatalf("exported log leaked %q:\n%s", leak, content)
		}
	}
	for _, want := range []string{
		"profile=PLANO-ID3",
		"••:••:••:••:••:••@wlan1: disconnected",
		"script error: username=•••&acao=retry",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("exported log missing %q:\n%s", want, content)
		}
	}
	verifyLogExportFailsClosed(t, r, dest, content)
}

func verifyLogExportFailsClosed(t *testing.T, r *operationalRig, dest, previous string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(r.root, "state", "companies", r.profile+".db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE ppp_catalog SET body='invalid'"); err != nil {
		t.Fatal(err)
	}
	code := r.app.ExportDeviceLog(r.profile, r.activation, equipment.LogInput{
		DeviceID: r.device.ID, Period: equipment.LogPeriod24h,
	})
	if code != string(equipment.Unavailable) {
		t.Fatalf("ExportDeviceLog continued after catalog failure: %s", code)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != previous {
		t.Fatalf("failed export changed the destination: %v", err)
	}
}
