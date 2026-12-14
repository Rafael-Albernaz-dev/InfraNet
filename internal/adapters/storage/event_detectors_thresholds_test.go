package storage

import (
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestDetectorMetricEpisodesCloseAfterRecoveryWindow(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	aceite2BPingBuckets(t, j, id, now, 30, 160)
	aceite2BExec(t, j, `UPDATE monitoring_device_buckets SET ping_probes=2,
		cpu_min_x10=930,cpu_max_x10=950,cpu_n=1 WHERE device_id=?`, id)
	aceite2BRun(t, j, now)
	for _, kind := range []string{"LATENCY_HIGH", "PACKET_LOSS", "CPU_HIGH"} {
		detectorExpect(t, j, id, kind, "open")
	}
	recovered := now.Add(5 * time.Minute)
	aceite2BPingBuckets(t, j, id, recovered, 30, 110)
	aceite2BExec(t, j, `UPDATE monitoring_device_buckets SET cpu_min_x10=720,cpu_max_x10=750,cpu_n=1 WHERE bucket>?`, now.Unix())
	aceite2BRun(t, j, recovered)
	for _, kind := range []string{"LATENCY_HIGH", "PACKET_LOSS", "CPU_HIGH"} {
		detectorExpect(t, j, id, kind, "closed")
	}
}

func TestDetectorRequiresAReplyAndSustainedCPU(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	aceite2BPingBuckets(t, j, id, now, 30, 160)
	aceite2BExec(t, j, `UPDATE monitoring_device_buckets SET ping_replies=0,ping_rtt_n=0,cpu_min_x10=990,
		cpu_max_x10=990,cpu_n=1 WHERE device_id=?`, id)
	aceite2BExec(t, j, `UPDATE monitoring_device_buckets SET cpu_min_x10=810 WHERE bucket=?`, now.Add(-time.Minute).Unix())
	aceite2BRun(t, j, now)
	for _, kind := range []string{"LATENCY_HIGH", "PACKET_LOSS", "CPU_HIGH"} {
		detectorExpect(t, j, id, kind, "")
	}
}

func TestDetectorUsesTwoEmptyReadingsThenClosesOnReturn(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	add := func(at time.Time, n int) {
		t.Helper()
		aceite2BExec(t, j, "INSERT INTO ap_client_samples VALUES(?,?,?)", id, equipment.PPTime(at), n)
	}
	add(now.Add(-time.Minute), 2)
	add(now, 0)
	aceite2BRun(t, j, now)
	detectorExpect(t, j, id, "SECTOR_EMPTY", "")
	add(now.Add(20*time.Second), 0)
	aceite2BRun(t, j, now.Add(20*time.Second))
	detectorExpect(t, j, id, "SECTOR_EMPTY", "open")
	add(now.Add(40*time.Second), 1)
	aceite2BRun(t, j, now.Add(40*time.Second))
	detectorExpect(t, j, id, "SECTOR_EMPTY", "closed")
}

func TestDetectorAPCapacityUsesSavedPanelWarningThreshold(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	aceite2BExec(t, j, `INSERT INTO radio_profiles VALUES(?, '{"warning":11,"critical":12}')`, id)
	for i := 0; i <= 5; i++ {
		aceite2BExec(t, j, "INSERT INTO ap_client_samples VALUES(?,?,11)", id, equipment.PPTime(now.Add(-time.Duration(i)*time.Minute)))
	}
	aceite2BRun(t, j, now.Add(-time.Minute))
	detectorExpect(t, j, id, "AP_FULL", "")
	aceite2BRun(t, j, now)
	detectorExpect(t, j, id, "AP_FULL", "open")
	for i := 1; i <= 6; i++ {
		aceite2BExec(t, j, "INSERT INTO ap_client_samples VALUES(?,?,10)", id, equipment.PPTime(now.Add(time.Duration(i)*time.Minute)))
	}
	aceite2BRun(t, j, now.Add(5*time.Minute))
	detectorExpect(t, j, id, "AP_FULL", "open")
	aceite2BRun(t, j, now.Add(6*time.Minute))
	detectorExpect(t, j, id, "AP_FULL", "closed")
}

func TestDetectorReadsPPPoERefusalAndClosesWhenLoginSucceeds(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	dlog := equipment.DeviceLog{MaxID: 3}
	for i := 0; i < 3; i++ {
		dlog.Lines = append(dlog.Lines, equipment.LogLine{ID: uint64(i + 1), At: now.Add(time.Duration(i-3) * time.Minute),
			Topics: "pppoe,ppp,info", Message: "user local-probe authentication failed"})
	}
	if code := j.st.SaveDeviceLog(t.Context(), companyX, target, dlog); code != equipment.OK {
		t.Fatal(code)
	}
	aceite2BRun(t, j, now)
	detectorExpect(t, j, id, "PPP_AUTH_REFUSED", "open")
	if got := aceite2BSubject(t, j, id, "PPP_AUTH_REFUSED"); got != "local-probe" {
		t.Fatalf("PPPoE refusal subject: %q", got)
	}
	at := now.Add(time.Minute)
	aceite2BExec(t, j, `INSERT INTO session_history(device_id,login,session_key,kind,connected_at,row_json)
		VALUES(?,'local-probe','local-reconnect','session',?,'{}')`, id, equipment.PPTime(at))
	aceite2BRun(t, j, at)
	detectorExpect(t, j, id, "PPP_AUTH_REFUSED", "closed")
	aceite2BRun(t, j, at)
	detectorExpect(t, j, id, "PPP_AUTH_REFUSED", "closed")
}

func TestDetectorEmitsSinglePointForMaterialConfigChange(t *testing.T) {
	j, target := ppStoreSetup(t)
	id, now := target.Device.ID, detectorTestNow
	for i, stamp := range []string{"previous", "previous", "changed"} {
		aceite2BExec(t, j, `INSERT INTO config_versions VALUES(?,?,?,'auto','rsc',1,?,1,1,x'00')`,
			fmt.Sprintf("local-version-%d", i), id, equipment.PPTime(now.Add(time.Duration(i-3)*time.Minute)), stamp)
	}
	aceite2BRun(t, j, now)
	aceite2BRun(t, j, now)
	detectorExpect(t, j, id, "CONFIG_CHANGED", "point")
}
