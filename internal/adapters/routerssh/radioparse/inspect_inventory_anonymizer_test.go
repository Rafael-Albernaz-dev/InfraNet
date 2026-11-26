package radioparse

import "testing"

func TestInventoryProbeRetainsStructureWithoutCredentialsOrSubscriberData(t *testing.T) {
	raw := " 0 X address=192.0.2.33 secret=test-secret community=test-community\n" +
		"  name=customer01 password=test-password wpa2-pre-shared-key=test-wireless\n" +
		"  security-profile=private-profile comment=\"subscriber test name\"\n" +
		"  trap-community: test-trap\n  cpu-load: 9%\n12345678\n;;; test comment\n"
	want := " 0 X address=[anonimizado]\nname=[anonimizado]\n" +
		"security-profile=[anonimizado] comment=[anonimizado]\n  cpu-load: [anonimizado]"
	if got := AnonymizeInventoryProbe(raw, "radius-servers"); got != want {
		t.Fatalf("unexpected golden: %q", got)
	}
	if got := AnonymizeInventoryProbe("17\n", "registration-count"); got != "17" {
		t.Fatalf("count-only golden: %q", got)
	}
}

func TestOperationalProbeGoldensKeepShapesAndRemovePrivateValues(t *testing.T) {
	for _, test := range []struct{ probe, raw, want string }{
		{"firewall-address-lists", "private-list\nother-private-list\nprivate-list\n", "lista-1=2\nlista-2=1"},
		{"firewall-filter-stats", "0 X ;;; private-comment 192.0.2.3\n chain=forward action=accept packets=23 bytes=99",
			"0 X comment=[anonimizado]\nchain=[anonimizado] action=[anonimizado] packets=[anonimizado] bytes=[anonimizado]"},
		{"dhcp-leases", "0 address=192.0.2.3 mac-address=00:11:22:33:44:55 host-name=private-host",
			"0 address=[anonimizado] mac-address=[anonimizado] host-name=[anonimizado]"},
		{"system-license", "software-id: private-id\nserial-number: private-serial\nlevel: 6",
			"software-id: [anonimizado]\nserial-number: [anonimizado]\nlevel: [anonimizado]"},
		{"system-history", `action="private-action" by=private-login time=10:00 policy=write undo="password=private-undo"`,
			"action=[anonimizado] by=[anonimizado] time=[anonimizado] policy=[anonimizado]"},
		{"system-history", `0 ADMIN action="private-action" by=private-login`, "0 action=[anonimizado] by=[anonimizado]"},
		{"user-ssh-keys", "Columns: USER, KEY-TYPE, BITS, INFO\n0 private-user ed25519 256 ssh-ed25519 private-key",
			"columns: user key-type bits info"},
		{"system-health-detail", "0 name=psu1-voltage value=25.6 type=V status=ok\nname=private-sensor value=4 type=C",
			"name=psu1-voltage unit=V state=true"},
		{"system-reboot-log", "router rebooted without proper shutdown, private-log", "reason=unexpected-shutdown"},
	} {
		if got := AnonymizeInventoryProbe(test.raw, test.probe); got != test.want {
			t.Errorf("%s golden = %q want %q", test.probe, got, test.want)
		}
	}
}
