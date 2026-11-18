package routerssh_test

import (
	"context"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
	"log"
	"os"
	"strings"
	"testing"
)

func TestReadRadioLogsIgnoredMonitorFieldWithoutValue(t *testing.T) {
	raw, err := os.ReadFile("radioparse/testdata/l07_ap_v6_real.txt")
	if err != nil {
		t.Fatal(err)
	}
	payload := strings.Replace(string(raw), "noise-floor: -107dBm", "noise-floor: -999dBm", 1)
	if payload == string(raw) {
		t.Fatal("mutation absent")
	}

	peer, err := sshfixture.Start(sshfixture.Config{
		Family: "v6",
		Command: func(cmd string) (string, bool) {
			if strings.Contains(cmd, "L07-MONITORS") {
				return payload, true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	var logBuf syncLogBuffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	d := equipment.Device{
		ID:          "ap-monitor-log-id",
		Role:        equipment.RoleAP,
		Address:     "127.0.0.1",
		Port:        peer.Port(),
		Fingerprint: peer.Fingerprint(),
	}
	reading, code := (routerssh.Adapter{}).ReadRadio(
		context.Background(), d, "reader", sshfixture.Password,
		equipment.RadioRouterOSWirelessV6, func() equipment.Code { return equipment.OK },
	)
	if code != equipment.OK || reading == nil || len(reading.Clients) != 6 {
		t.Fatalf("ReadRadio failed: code=%s reading=%+v", code, reading)
	}
	logged := logBuf.String()
	if !strings.Contains(logged, "field=noise-floor") || !strings.Contains(logged, "device="+d.ID) {
		t.Fatalf("expected monitor field in log, got %q", logged)
	}
	if strings.Contains(logged, "-999dBm") {
		t.Fatalf("metric value leaked to log: %q", logged)
	}
}

func TestReadRadioLogsIgnoredClientMetricShapeWithoutIdentity(t *testing.T) {
	raw, err := os.ReadFile("radioparse/testdata/l07_ap_v6_real.txt")
	if err != nil {
		t.Fatal(err)
	}
	payload := strings.Replace(string(raw), "signal-to-noise=41dB", "signal-to-noise=-3dB", 1)
	if payload == string(raw) {
		t.Fatal("mutation absent")
	}

	peer, err := sshfixture.Start(sshfixture.Config{
		Family: "v6",
		Command: func(cmd string) (string, bool) {
			if strings.Contains(cmd, "L07-MONITORS") {
				return payload, true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	var logBuf syncLogBuffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	d := equipment.Device{
		ID:          "ap-client-log-id",
		Role:        equipment.RoleAP,
		Address:     "127.0.0.1",
		Port:        peer.Port(),
		Fingerprint: peer.Fingerprint(),
	}
	reading, code := (routerssh.Adapter{}).ReadRadio(
		context.Background(), d, "reader", sshfixture.Password,
		equipment.RadioRouterOSWirelessV6, func() equipment.Code { return equipment.OK },
	)
	if code != equipment.OK || reading == nil || len(reading.Clients) != 6 {
		t.Fatalf("ReadRadio failed: code=%s reading=%+v", code, reading)
	}
	logged := logBuf.String()
	want := "event=client_metric_ignored device=" + d.ID + " interface=Virtual-p03 field=signal-to-noise shape=-9dB"
	if !strings.Contains(logged, want) {
		t.Fatalf("expected %q in log, got %q", want, logged)
	}
	for _, forbidden := range []string{"-3dB", "CPE-I2", "02:00:00:00:10:04"} {
		if strings.Contains(logged, forbidden) {
			t.Fatalf("sensitive/raw value %q leaked to log: %q", forbidden, logged)
		}
	}
}

func TestReadRadioGoldenCaptureAndIdentificationPartialReason(t *testing.T) {
	raw, err := os.ReadFile("radioparse/testdata/l07_avulso_station_v6.txt")
	if err != nil {
		t.Fatal(err)
	}
	idText, _, _ := strings.Cut(string(raw), "L07-AVULSO-HEALTH")
	idText = strings.ReplaceAll(idText, "L07-AVULSO-RESOURCE", "L07-ID-RESOURCE")
	idText = strings.ReplaceAll(idText, "L07-AVULSO-PACKAGES", "L07-ID-PACKAGES")
	idText = strings.ReplaceAll(idText, "L07-AVULSO-BOARD", "L07-ID-BOARD")
	idText += "L07-ID-DONE\n"
	idNoModel := strings.Replace(idText, "model: RBLHG-5HPnD", "model: ", 1)

	peer, err := sshfixture.Start(sshfixture.Config{
		ServerVersion: "SSH-2.0-ROSSSH",
		Command: func(cmd string) (string, bool) {
			if strings.Contains(cmd, "L07-ID-RESOURCE") {
				return idNoModel, true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	d := equipment.Device{
		ID:          "ap-id-partial-id",
		Role:        equipment.RoleAP,
		Address:     "127.0.0.1",
		Port:        peer.Port(),
		Fingerprint: peer.Fingerprint(),
	}
	capture := routerssh.BeginRadioGolden(d.ID)
	defer capture.Close()

	reading, code := (routerssh.Adapter{}).ReadRadio(
		context.Background(), d, "reader", sshfixture.Password,
		equipment.RadioStandalone, func() equipment.Code { return equipment.OK },
	)
	if code != equipment.Partial || reading == nil || reading.Failure == nil || reading.Failure.Reason != "identification" {
		t.Fatalf("expected Partial identification reason, got code=%s reading=%+v", code, reading)
	}
	golden, ok := capture.Result()
	if !ok || !strings.Contains(golden, "L07-ID-RESOURCE") {
		t.Fatalf("expected golden capture on partial identification, ok=%v golden=%q", ok, golden)
	}
}
