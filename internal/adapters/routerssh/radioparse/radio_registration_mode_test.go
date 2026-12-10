package radioparse

import (
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestParseRadioRegistrationClassifiesStationModeMixedAndUnknownModes(t *testing.T) {
	t.Parallel()
	const stationOnly = "L07-INTERFACES\n" +
		" 0  R name=\"wlan1\" mac-address=02:00:00:00:10:01 mode=station-bridge ssid=\"ENLACE\"\n" +
		" 1 X  name=\"wlan2\" mac-address=02:00:00:00:10:02 mode=ap-bridge ssid=\"DESLIGADA\"\n" +
		"L07-CLIENTS\n" +
		" 0 interface=wlan1 mac-address=02:00:00:00:99:01 ap=yes uptime=1h last-activity=0s\n" +
		"L07-DONE"
	if r, code := ParseRadioRegistration(stationOnly); code != equipment.APRegistrationStationMode || r != nil {
		t.Fatalf("all active interfaces in station* must return APRegistrationStationMode: code=%s r=%+v", code, r)
	}

	const mixedStationAndAP = "L07-INTERFACES\n" +
		" 0  R name=\"wlan1\" mac-address=02:00:00:00:10:01 mode=station-wds ssid=\"ENLACE\"\n" +
		" 1  R name=\"wlan2 \" mac-address=02:00:00:00:10:02 mode=ap-bridge ssid=\"PAINEL\"\n" +
		"L07-CLIENTS\n" +
		" 0 interface=wlan1 mac-address=02:00:00:00:99:01 ap=yes uptime=1h last-activity=0s\n" +
		" 1 interface=\"wlan2 \" mac-address=02:00:00:00:20:01 radio-name=\"CPE-1\" uptime=2h last-activity=1s\n" +
		"L07-DONE"
	r, code := ParseRadioRegistration(mixedStationAndAP)
	if code != equipment.OK || r == nil || len(r.Interfaces) != 1 || len(r.Clients) != 1 {
		t.Fatalf("at least one active AP interface must return clients: code=%s r=%+v", code, r)
	}
	if r.Interfaces[0].Name != "wlan2" || r.Clients[0].Interface != "wlan2" {
		t.Fatalf("interface name with trailing space must be trimmed for display: iface=%q client=%q",
			r.Interfaces[0].Name, r.Clients[0].Interface)
	}

	for name, wire := range map[string]string{
		"nenhuma ativa": "L07-INTERFACES\n" +
			" 0 X  name=\"wlan1\" mac-address=02:00:00:00:10:01 mode=station-bridge ssid=\"OFF\"\n" +
			"L07-CLIENTS\nL07-DONE",
		"modo desconhecido": "L07-INTERFACES\n" +
			" 0  R name=\"wlan1\" mac-address=02:00:00:00:10:01 mode=alignment-only ssid=\"ALIGN\"\n" +
			"L07-CLIENTS\nL07-DONE",
	} {
		if _, got := ParseRadioRegistration(wire); got != equipment.RadioCodeUnsupported {
			t.Fatalf("%s: expected RadioCodeUnsupported, got %s", name, got)
		}
	}
}

func TestParseRadioAPTrimsInterfaceNameWhileMatchingRouterKey(t *testing.T) {
	t.Parallel()
	base := readRadioGolden(t, "l07_ap_v6_real.txt")
	spaced := strings.ReplaceAll(base, `name="wlan1"`, `name="wlan1 "`)
	spaced = strings.ReplaceAll(spaced, `master-interface=wlan1`, `master-interface="wlan1 "`)
	spaced = strings.ReplaceAll(spaced, "L07-INTERFACE=wlan1\n", "L07-INTERFACE=wlan1 \n")
	spaced = strings.ReplaceAll(spaced, "interface=wlan1 ", `interface="wlan1 " `)
	r, code := ParseRadioAP(spaced)
	if code != equipment.OK || r == nil {
		t.Fatalf("expected OK with trailing-space interface name, got code=%s r=%+v", code, r)
	}
	if r.Interfaces[0].Master != "wlan1" || r.Interfaces[1].Name != "wlan1" {
		t.Fatalf("expected trimmed master and interface names, got %+v", r.Interfaces)
	}
}
