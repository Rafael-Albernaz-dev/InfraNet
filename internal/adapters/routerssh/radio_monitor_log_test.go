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
