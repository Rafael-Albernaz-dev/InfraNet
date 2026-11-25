package ipc

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type stubLogReader struct {
	calledDevice string
	code         equipment.Code
}

func (s *stubLogReader) ReadDeviceLog(_ context.Context, _, deviceID string) equipment.Code {
	s.calledDevice = deviceID
	return s.code
}

func TestDeviceLogListReadAndMaskedInspector(t *testing.T) {
	fx := newInspectFixture(t)
	reader := &stubLogReader{code: equipment.OK}
	AttachDeviceLog(fx.server, fx.store, reader)
	ctx := context.Background()
	target, code := fx.store.ReadPPTarget(ctx, fx.companyID, fx.concID, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	now := time.Now().UTC().Truncate(time.Second)
	saveCatalogCode := fx.store.SavePPPCatalog(ctx, fx.companyID, target.Device, target.Credential.Metadata.Revision,
		&equipment.PPReadResult{
			Scope: equipment.PPPCatalogScope,
			Ended: equipment.PPTime(now),
			Rows: []equipment.PPReadRow{
				{Entry: &equipment.PPPEntry{Kind: "secret", Name: "cliente-0042", Service: "pppoe"}},
				{Entry: &equipment.PPPEntry{Kind: "l2tp", Name: "l2tp-0042"}},
			},
		})
	if saveCatalogCode != equipment.OK {
		t.Fatal(saveCatalogCode)
	}
	catalog := seedRemovedLogLogin(t, fx, now)
	rawSecretLine := `ppp secret <cliente-0081> added by script:erp_login_local (*8666 = /ppp secret add ` +
		`comment="SGP:FULANO DE TAL" disabled=yes name=cliente-0081 profile=PLANO-ID3 service=pppoe)`
	dlog := equipment.DeviceLog{
		Lines: []equipment.LogLine{
			{ID: 1, At: now.Add(-15 * time.Minute), Topics: "system,info", Message: rawSecretLine},
			{ID: 2, At: now.Add(-10 * time.Minute), Topics: "system,error,critical",
				Message: "login failure for user erp from 192.0.2.250 via api"},
			{ID: 3, At: now.Add(-5 * time.Minute), Topics: "wireless,info",
				Message: "02:00:5E:00:00:21@wlan1: disconnected, extensive data loss, signal strength -78"},
			{ID: 4, At: now.Add(-2 * time.Minute), Topics: "script,error",
				Message: "script error: username=cliente-0042&user=l2tp-0042&removed=ex-cliente-42&acao=retry"},
		},
		MaxID: 4,
	}
	if c := fx.store.SaveDeviceLog(ctx, fx.companyID, target, dlog); c != equipment.OK {
		t.Fatal(c)
	}
	verifyDeviceLogListAndRead(t, ctx, fx, reader, rawSecretLine)
	verifyInspectorLogAndEventsMasking(t, ctx, fx)
	if _, err := catalog.Exec("UPDATE ppp_secret_removals SET entry_json='invalid'"); err != nil {
		t.Fatal(err)
	}
	if rows, code := fx.inspector.Log(ctx, "Concentrador-Teste", 24*time.Hour, "", false); code != foundation.Unavailable || rows != nil {
		t.Fatalf("inspector returned log rows after catalog failure: code=%s rows=%d", code, len(rows))
	}
}

func seedRemovedLogLogin(t *testing.T, fx *inspectFixture, now time.Time) *sql.DB {
	t.Helper()
	path := filepath.Join(filepath.Dir(fx.runtimeDir), "state", "companies", fx.companyID+".db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	stamp := equipment.PPTime(now)
	if _, err = db.Exec(`INSERT INTO ppp_secret_removals(device_id,login,entry_json,missing_at,removed_at)
 VALUES(?,'ex-cliente-42','{"name":"ex-cliente-42"}',?,?)`, fx.concID, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	return db
}

func verifyDeviceLogListAndRead(
	t *testing.T, ctx context.Context, fx *inspectFixture, reader *stubLogReader, rawSecretLine string,
) {
	t.Helper()
	listResp := fx.uiClient.Call(ctx, Request{
		Op:                 "log.list",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{DeviceID: fx.concID, Period: equipment.LogPeriod1h},
	})
	if listResp.Code != foundation.OK || listResp.Data == nil || listResp.Data.DeviceLog == nil {
		t.Fatalf("log.list failed: code=%s data=%+v", listResp.Code, listResp.Data)
	}
	view := listResp.Data.DeviceLog
	if view.Total != 4 || len(view.Rows) != 4 {
		t.Fatalf("expected 4 local rows, got total=%d rows=%+v", view.Total, view.Rows)
	}
	if view.Rows[3].Message != rawSecretLine {
		t.Fatalf("local desktop log.list must remain unmasked, got %q", view.Rows[3].Message)
	}
	probResp := fx.uiClient.Call(ctx, Request{
		Op:                 "log.list",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{DeviceID: fx.concID, Problems: true, Period: equipment.LogPeriod24h},
	})
	if probResp.Code != foundation.OK || probResp.Data.DeviceLog.Total != 2 {
		t.Fatalf("expected 2 problem rows, got %+v", probResp)
	}
	readResp := fx.uiClient.Call(ctx, Request{
		Op:                 "log.read",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{DeviceID: fx.concID},
	})
	if readResp.Code != foundation.OK || reader.calledDevice != fx.concID {
		t.Fatalf("log.read failed: code=%s called=%s", readResp.Code, reader.calledDevice)
	}
	verifyDeviceLogAllAndLoginFilter(t, ctx, fx)
}

func verifyDeviceLogAllAndLoginFilter(t *testing.T, ctx context.Context, fx *inspectFixture) {
	t.Helper()
	allResp := fx.uiClient.Call(ctx, Request{
		Op:                 "log.list",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{Period: equipment.LogPeriod24h},
	})
	if allResp.Code != foundation.OK || allResp.Data == nil || allResp.Data.DeviceLog == nil {
		t.Fatalf("log.list all devices failed: code=%s data=%+v", allResp.Code, allResp.Data)
	}
	allView := allResp.Data.DeviceLog
	if allView.Total != 4 || allView.Rows[0].DeviceID != fx.concID || allView.Rows[0].Device == "" {
		t.Fatalf("unexpected all-device log rows: %+v", allView)
	}
	loginResp := fx.uiClient.Call(ctx, Request{
		Op:                 "log.list",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{DeviceID: fx.concID, Login: "cliente-0042", Period: equipment.LogPeriod24h},
	})
	if loginResp.Code != foundation.OK || loginResp.Data == nil || loginResp.Data.DeviceLog == nil ||
		loginResp.Data.DeviceLog.Total != 1 || !strings.Contains(loginResp.Data.DeviceLog.Rows[0].Message, "cliente-0042") {
		t.Fatalf("log.list login filter failed: code=%s data=%+v", loginResp.Code, loginResp.Data)
	}
	emptyRead := fx.uiClient.Call(ctx, Request{
		Op:                 "log.read",
		ExpectedProfile:    fx.uiClient.profile,
		ExpectedActivation: fx.uiClient.activation,
		DeviceLog:          &equipment.LogInput{},
	})
	if emptyRead.Code != foundation.Invalid {
		t.Fatalf("log.read with empty device_id must fail with INVALID_REQUEST, got %s", emptyRead.Code)
	}
}

func verifyInspectorLogAndEventsMasking(t *testing.T, ctx context.Context, fx *inspectFixture) {
	t.Helper()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	rows, fcode := fx.inspector.Log(ctx, "Concentrador-Teste", 24*time.Hour, "", false)
	if fcode != foundation.OK || len(rows) != 4 {
		t.Fatalf("inspector log: code=%s len=%d", fcode, len(rows))
	}
	var scriptMasked bool
	for _, row := range rows {
		for _, leak := range []string{"cliente-0081", "cliente-0042", "l2tp-0042", "ex-cliente-42", "FULANO", "02:00:5E:00:00:21"} {
			if strings.Contains(row.Message, leak) {
				t.Fatalf("inspector log leaked subscriber identifier %q in %q", leak, row.Message)
			}
		}
		scriptMasked = scriptMasked || row.Message == "script error: username=•••&user=•••&removed=•••&acao=retry"
	}
	if !scriptMasked {
		t.Fatal("the output lost technical URL details")
	}
	events, ecode := fx.inspector.Events(ctx, "Concentrador-Teste", 24*time.Hour, "WIRELESS_DROP", false)
	if ecode != foundation.OK || len(events) != 1 || strings.Contains(events[0].Reason, "02:00:5E:00:00:21") {
		t.Fatalf("inspector events wireless drop not masked: code=%s events=%+v", ecode, events)
	}
}
