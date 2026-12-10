package routerssh_test

import (
	"context"
	"sync/atomic"
	"testing"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/testsupport/sshfixture"
)

func TestLiveAPRegistrationReportsStationModeAndRecoversOnSameConnection(t *testing.T) {
	var apMode atomic.Bool
	other := liveReuseCommandHandler(deviceparse.LiveAPScript)
	peer, device := livePeer(t, sshfixture.Config{Command: func(cmd string) (string, bool) {
		if cmd != radioparse.RadioRegistrationCommand {
			return other(cmd)
		}
		if apMode.Load() {
			return registrationForMode("ap-bridge"), true
		}
		return registrationForMode("station-bridge"), true
	}})
	ctx := context.Background()
	session, fault := routerssh.OpenLive(ctx, device, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer session.Close()
	target := pulse.ReadTarget{Role: equipment.RoleAP}
	reading, fault := session.Read(ctx, target)
	if fault != pulse.ReadOK || reading.APRegistrationCode != equipment.APRegistrationStationMode ||
		reading.APRegistration != nil || reading.CPU != 99 || reading.Log == nil {
		t.Fatalf("station mode must preserve the regular CPU and log reading: %s, %+v", fault, reading)
	}
	apMode.Store(true)
	reading, fault = session.Read(ctx, target)
	if fault != pulse.ReadOK || reading.APRegistrationCode != equipment.OK ||
		reading.APRegistration == nil || len(reading.APRegistration.Clients) != 1 || peer.Auth.Load() != 1 {
		t.Fatalf("AP mode must restore clients on the same SSH connection: %s, %+v", fault, reading)
	}
}

func registrationForMode(mode string) string {
	return "L07-INTERFACES\n" +
		" 0  R name=\"wlan1\" mac-address=02:00:00:00:10:01 mode=" + mode + " ssid=\"FIXTURE\"\n" +
		"L07-CLIENTS\n" +
		" 0 interface=wlan1 mac-address=02:00:00:00:20:01 radio-name=\"CPE-1\" uptime=2h last-activity=1s\n" +
		"L07-DONE"
}
