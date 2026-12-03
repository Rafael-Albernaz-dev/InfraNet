package storage

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

func TestDeviceLogMatrixGroupingCountsAndRestartIdempotence(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	base := time.Now().UTC().Add(-60 * time.Hour).Truncate(time.Second)
	verifyLoginFailureTwoDayRollup(t, j, target, base)
	verifyERPScriptBatchConfigChange(t, j, target, base.Add(50*time.Hour))
	verifyDuplexGroupingAndRestartIdempotence(t, j, target, base.Add(55*time.Hour))
}

func verifyLoginFailureTwoDayRollup(t *testing.T, j *journey, target equipment.PPTarget, base time.Time) {
	t.Helper()
	loginLines := make([]equipment.LogLine, 0, 546)
	for i := range 546 {
		loginLines = append(loginLines, equipment.LogLine{
			ID:      uint64(i + 1),
			At:      base.Add(time.Duration(i) * 5 * time.Minute),
			Topics:  "system,error,critical",
			Message: "login failure for user erp from 192.0.2.250 via api",
		})
	}
	aceiteLogSave(t, j, target, loginLines...)
	ev, total, c := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{
		DeviceID: target.Device.ID, Kind: devicelog.EventLoginFailure,
	})
	if c != equipment.OK || total != 1 || ev[0].Count != 546 {
		t.Fatalf("expected 1 LOGIN_FAILURE with count=546, got code=%s total=%d ev=%+v", c, total, ev)
	}
}

func verifyERPScriptBatchConfigChange(t *testing.T, j *journey, target equipment.PPTarget, erpAt time.Time) {
	t.Helper()
	erpLines := make([]equipment.LogLine, 0, 85)
	for i := range 85 {
		action := "added"
		if i >= 40 && i < 65 {
			action = "removed"
		} else if i >= 65 {
			action = "changed"
		}
		erpLines = append(erpLines, equipment.LogLine{
			ID:      uint64(1000 + i),
			At:      erpAt,
			Topics:  "system,info",
			Message: fmt.Sprintf("ppp secret <c-%d> %s by script:erp_sync/action:%d", i, action, i),
		})
	}
	aceiteLogSave(t, j, target, erpLines...)
	ev, total, c := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{
		DeviceID: target.Device.ID, Kind: devicelog.EventConfigChange,
	})
	if c != equipment.OK || total != 1 || ev[0].Count != 85 || ev[0].After != "added=40 removed=25 changed=20" {
		t.Fatalf("expected 1 CONFIG_CHANGE with 85 changes, got code=%s total=%d ev=%+v", c, total, ev)
	}
}

func verifyDuplexGroupingAndRestartIdempotence(t *testing.T, j *journey, target equipment.PPTarget, duplexAt time.Time) {
	t.Helper()
	duplexLines := make([]equipment.LogLine, 0, 120)
	for i := range 120 {
		duplexLines = append(duplexLines, equipment.LogLine{
			ID:      uint64(2000 + i),
			At:      duplexAt.Add(time.Duration(i) * 30 * time.Second),
			Topics:  "interface,warning",
			Message: "ether1 excessive or late collision, link duplex mismatch?",
		})
	}
	aceiteLogSave(t, j, target, duplexLines...)
	aceiteLogSave(t, j, target, duplexLines...)
	rows, rtotal := aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID, Category: devicelog.CatInterface})
	if rtotal != 1 || rows[0].Repeat != 120 {
		t.Fatalf("expected 1 duplex row with repeat=120 after restart re-read, got total=%d rows=%+v", rtotal, rows)
	}
}

func TestDeviceLogStructuredDetailsForAllEventKinds(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	aceiteLogSave(t, j, target,
		equipment.LogLine{ID: 1, At: t0, Topics: "system,info,account",
			Message: "user tecnico logged in from 192.0.2.10 via winbox"},
		equipment.LogLine{ID: 2, At: t0.Add(time.Second), Topics: "script,error",
			Message: `script error: failure on <cliente-9> comment="FULANO"`},
		equipment.LogLine{ID: 3, At: t0.Add(2 * time.Second), Topics: "l2tp,ppp,info",
			Message: "SGP-L2TP: terminating... - peer is not responding"},
		equipment.LogLine{ID: 4, At: t0.Add(3 * time.Second), Topics: "wireless,info",
			Message: "02:00:5E:00:00:21@wlan1: disconnected, extensive data loss, signal strength -78"},
		equipment.LogLine{ID: 5, At: t0.Add(4 * time.Second), Topics: "system,error,critical",
			Message: "router was rebooted without proper shutdown, probably power outage"},
	)
	ev, total, c := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{DeviceID: target.Device.ID})
	if c != equipment.OK || total != 5 {
		t.Fatalf("expected 5 events, got code=%s total=%d", c, total)
	}
	byKind := map[string]equipment.EventRow{}
	for _, row := range ev {
		byKind[row.Kind] = row
	}
	if acc := byKind[devicelog.EventDeviceAccess]; acc.Before != "192.0.2.10" || acc.After != "winbox" {
		t.Fatalf("DEVICE_ACCESS detail wrong: %+v", acc)
	}
	if sc := byKind[devicelog.EventScriptError]; sc.After != `failure on <•••> comment="•••"` {
		t.Fatalf("SCRIPT_ERROR detail must be masked: %+v", sc)
	}
	if vpn := byKind[devicelog.EventVPNDown]; vpn.Subject != "SGP-L2TP" || vpn.After != "peer is not responding" {
		t.Fatalf("VPN_DOWN detail wrong: %+v", vpn)
	}
	if w := byKind[devicelog.EventRadioClientDrop]; w.Before != "extensive data loss" || w.After != "-78" {
		t.Fatalf("WIRELESS_DROP detail wrong: %+v", w)
	}
	if p := byKind[devicelog.EventPowerReboot]; p.Source != equipment.EventSourceRouterLog || p.Count != 1 {
		t.Fatalf("POWER_REBOOT wrong: %+v", p)
	}
}

func TestDeviceLogRadiusFallbackGroups55SecretChangesIntoOneEvent(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-30 * time.Minute).Truncate(time.Second)
	lines := make([]equipment.LogLine, 0, 55)
	for i := range 55 {
		lines = append(lines, equipment.LogLine{
			ID:     uint64(i + 1),
			At:     t0,
			Topics: "system,info",
			Message: fmt.Sprintf(
				"ppp secret <cliente-%04d> changed by netwatch:type: simple, host: 192.0.2.1/action:93 "+
					"(/ppp secret set cliente-%04d disabled=no)", i+1, i+1),
		})
	}
	aceiteLogSave(t, j, target, lines...)
	ev, total, c := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{
		DeviceID: target.Device.ID, Kind: devicelog.EventRADIUSFallback,
	})
	if c != equipment.OK || total != 1 || ev[0].Count != 55 || ev[0].Subject != "192.0.2.1" ||
		ev[0].After != "ligou=55 desligou=0" {
		t.Fatalf("expected 1 RADIUS_FALLBACK with ligou=55, got code=%s total=%d ev=%+v", c, total, ev)
	}
	_, cfgTotal, cfgCode := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{
		DeviceID: target.Device.ID, Kind: devicelog.EventConfigChange,
	})
	if cfgCode != equipment.OK || cfgTotal != 0 {
		t.Fatalf("RADIUS fallback must not create CONFIG_CHANGE, got total=%d", cfgTotal)
	}
}

func TestDeviceLogListAllDevicesAndLoginFilterRespectsProfile(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	aceiteLogSave(t, j, target,
		equipment.LogLine{ID: 1, At: t0, Topics: "pppoe,ppp,info", Message: "<pppoe-cliente-0001>: logged in"},
		equipment.LogLine{ID: 2, At: t0.Add(time.Second), Topics: "pppoe,ppp,info", Message: "<pppoe-cliente-0002>: logged in"},
	)
	rows, total := aceiteDevLog(t, j, equipment.LogQuery{})
	if total != 2 || len(rows) != 2 || rows[0].DeviceID != target.Device.ID || rows[0].Device == "" {
		t.Fatalf("expected 2 rows with device info for all-device query, got total=%d rows=%+v", total, rows)
	}
	filtered, fTotal := aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID, Login: "cliente-0001"})
	if fTotal != 1 || len(filtered) != 1 || filtered[0].Message != "<pppoe-cliente-0001>: logged in" {
		t.Fatalf("expected 1 row for login filter, got total=%d rows=%+v", fTotal, filtered)
	}
	_, _, wrongProfile := j.st.ListDeviceLog(context.Background(), "other-company", equipment.LogQuery{})
	if wrongProfile != equipment.Changed {
		t.Fatalf("expected PROFILE_CHANGED for another profile, got %s", wrongProfile)
	}
}

func TestDeviceLogLoginFilterMatchesExactLoginWithoutPrefixLeak(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	aceiteLogSave(t, j, target,
		equipment.LogLine{ID: 1, At: t0, Topics: "pppoe,ppp,info", Message: "<pppoe-cliente-1>: logged in"},
		equipment.LogLine{ID: 2, At: t0.Add(time.Second), Topics: "pppoe,ppp,info", Message: "user cliente-1 authentication failed"},
		equipment.LogLine{ID: 3, At: t0.Add(2 * time.Second), Topics: "pppoe,ppp,info", Message: "<pppoe-cliente-10>: logged in"},
		equipment.LogLine{ID: 4, At: t0.Add(3 * time.Second), Topics: "pppoe,ppp,info", Message: "<pppoe-cliente-100>: logged in"},
		equipment.LogLine{ID: 5, At: t0.Add(4 * time.Second), Topics: "pppoe,ppp,info", Message: "user cliente-10 authentication failed"},
	)
	rows, total := aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID, Login: "cliente-1"})
	if total != 2 || len(rows) != 2 {
		t.Fatalf("expected exactly 2 rows for login=cliente-1, got total=%d rows=%+v", total, rows)
	}
	for _, row := range rows {
		if row.Message != "<pppoe-cliente-1>: logged in" && row.Message != "user cliente-1 authentication failed" {
			t.Fatalf("unexpected row leaked into cliente-1 filter: %+v", row)
		}
	}
}

func TestDeviceLogMarksOwnCredentialAccessOnRead(t *testing.T) {
	j, target := ppStoreSetup(t)
	var credUser string
	row := j.st.unit.QueryRow(
		"SELECT username FROM credentials WHERE id=?",
		target.Device.CredentialID,
	)
	if err := row.Scan(&credUser); err != nil || credUser == "" {
		t.Fatalf("failed to load credential username: %v (%q)", err, credUser)
	}
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	aceiteLogSave(t, j, target,
		equipment.LogLine{ID: 1, At: t0, Topics: "system,info,account",
			Message: fmt.Sprintf("user %s logged in from 127.0.0.1 via ssh", credUser)},
		equipment.LogLine{ID: 2, At: t0.Add(time.Second), Topics: "system,info,account",
			Message: fmt.Sprintf("user %s logged out from 127.0.0.1 via ssh", credUser)},
		equipment.LogLine{ID: 3, At: t0.Add(2 * time.Second), Topics: "system,info,account",
			Message: fmt.Sprintf("user %s logged in from 198.51.100.44 via winbox", credUser)},
		equipment.LogLine{ID: 4, At: t0.Add(3 * time.Second), Topics: "system,info,account",
			Message: "user outro logged in from 127.0.0.1 via ssh"},
	)
	rows, total := aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID})
	if total != 4 || len(rows) != 4 {
		t.Fatalf("expected 4 rows, got total=%d len=%d", total, len(rows))
	}
	ownByMsg := map[string]bool{}
	for _, r := range rows {
		ownByMsg[r.Message] = r.Own
	}
	if !ownByMsg[fmt.Sprintf("user %s logged in from 127.0.0.1 via ssh", credUser)] {
		t.Fatalf("expected own login to be marked own=true: %+v", ownByMsg)
	}
	if !ownByMsg[fmt.Sprintf("user %s logged out from 127.0.0.1 via ssh", credUser)] {
		t.Fatalf("expected own logout to be marked own=true: %+v", ownByMsg)
	}
	if ownByMsg[fmt.Sprintf("user %s logged in from 198.51.100.44 via winbox", credUser)] {
		t.Fatalf("expected different source IP to be marked own=false: %+v", ownByMsg)
	}
	if ownByMsg["user outro logged in from 127.0.0.1 via ssh"] {
		t.Fatalf("expected different user to be marked own=false: %+v", ownByMsg)
	}
}
