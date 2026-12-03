package devicelog

import "testing"

func TestEventDetailAndConfigCounts(t *testing.T) {
	before, after := EventDetail(EventDeviceAccess, "user tecnico logged in from 192.0.2.10 via winbox")
	if before != "192.0.2.10" || after != "winbox" {
		t.Fatalf("device access detail: got (%q, %q)", before, after)
	}
	_, after = EventDetail(EventScriptError, `script error: secret <cliente-1> comment="FULANO" already exists`)
	if after != `secret <•••> comment="•••" already exists` {
		t.Fatalf("script error must be masked: %q", after)
	}
	_, after = EventDetail(EventVPNDown, "SGP-L2TP: terminating... - peer is not responding")
	if after != "peer is not responding" {
		t.Fatalf("vpn down detail: %q", after)
	}
	before, after = EventDetail(EventRadioClientDrop,
		"02:00:5E:00:00:21@wlan1: disconnected, extensive data loss, signal strength -78")
	if before != "extensive data loss" || after != "-78" {
		t.Fatalf("wireless drop detail: got (%q, %q)", before, after)
	}
	acc := AccumulateConfigCounts("", ConfigAction("item added by script:erp"))
	acc = AccumulateConfigCounts(acc, ConfigAction("item removed by script:erp"))
	acc = AccumulateConfigCounts(acc, ConfigAction("item changed by script:erp"))
	acc = AccumulateConfigCounts(acc, ConfigAction("item added by script:erp"))
	if acc != "added=2 removed=1 changed=1" {
		t.Fatalf("config counts: %q", acc)
	}
}

func TestMaskPreservesTechnicalFieldsAndHidesSubscriberIdentifiers(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			"<l2tp-cliente-99>: terminating... - peer is not responding",
			"<l2tp-•••>: terminating... - peer is not responding",
		},
		{
			`ppp secret <foo> changed by ERP (name="joao silva" comment="SGP:JOAO" profile=PLANO-100M)`,
			`ppp secret <•••> changed by ERP (name="•••" comment="•••" profile=PLANO-100M)`,
		},
		{
			"ether1 link up (speed 1G, full duplex) 2001:db8:85a3::8a2e:370:7334",
			"ether1 link up (speed 1G, full duplex) 2001:db8:85a3::8a2e:370:7334",
		},
		{
			"aa:bb:cc:dd:ee:ff@wlan2: disconnected, received deauth",
			"••:••:••:••:••:••@wlan2: disconnected, received deauth",
		},
	}
	for _, tc := range cases {
		if got := Mask(tc.in); got != tc.want {
			t.Errorf("Mask(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	logins := map[string]bool{"cliente-0042": true}
	if got := MaskLogins("script error: failure on cliente-0042 already exists", logins); got !=
		"script error: failure on ••• already exists" {
		t.Fatalf("MaskLogins failed: %q", got)
	}
	rAcc := AccumulateRADIUSFallbackCounts("", RADIUSFallbackAction(
		"ppp secret <c> changed by netwatch:type: simple, host: 192.0.2.1 (/ppp secret set c disabled=no)"))
	rAcc = AccumulateRADIUSFallbackCounts(rAcc, RADIUSFallbackAction(
		"ppp secret <c> changed by netwatch:type: simple, host: 192.0.2.1 (/ppp secret set c disabled=yes)"))
	if rAcc != "ligou=1 desligou=1" {
		t.Fatalf("RADIUS fallback counts: %q", rAcc)
	}
}
func TestCatalogLoginsUseUnicodeBoundariesAndPreferTheLongestLogin(t *testing.T) {
	msg := "ana.maria&x=1; mana, ana٢, éana, ana|fim"
	got := MaskLogins(msg, map[string]bool{"ana": true, "ana.maria": true})
	if want := "•••&x=1; mana, ana٢, éana, •••|fim"; got != want {
		t.Fatalf("mask = %q, want %q", got, want)
	}
}

func TestMaskHidesPasswordsInCommandEcho(t *testing.T) {
	got := Mask(`changed by script (/ppp secret set *11 password="fake password" profile=test password=*BEEF)`)
	if want := `changed by script (/ppp secret set *11 password="•••" profile=test password=•••)`; got != want {
		t.Fatalf("mask = %q, want %q", got, want)
	}
}

func TestOwnDeviceAccessMatchesCredentialUserAndHostIP(t *testing.T) {
	ownIPs := map[string]bool{"192.0.2.5": true, "127.0.0.1": true}
	cases := []struct {
		name     string
		msg      string
		credUser string
		want     bool
	}{
		{"own login with host ip", "user infranet logged in from 192.0.2.5 via ssh", "infranet", true},
		{"own logout with host ip", "user infranet logged out from 192.0.2.5 via ssh", "infranet", true},
		{"own login without ip", "user infranet logged in via ssh", "infranet", true},
		{"own logout without ip", "user infranet logged out via ssh", "infranet", true},
		{"same user from another ip", "user infranet logged in from 192.0.2.99 via winbox", "infranet", false},
		{"other user from host ip", "user tecnico logged in from 192.0.2.5 via ssh", "infranet", false},
		{"empty credential", "user infranet logged in from 192.0.2.5 via ssh", "", false},
		{"non access line", "ether1 link down", "infranet", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsOwnDeviceAccess(tc.msg, tc.credUser, ownIPs); got != tc.want {
				t.Fatalf("IsOwnDeviceAccess(%q, %q) = %v, want %v", tc.msg, tc.credUser, got, tc.want)
			}
		})
	}
	if c := Classify("system,info,account", "user infranet logged out from 192.0.2.5 via ssh"); c.Event != "" {
		t.Fatalf("logout must not emit event, got %q", c.Event)
	}
	if c := Classify("system,info,account", "user infranet logged in from 192.0.2.5 via ssh"); c.Event != EventDeviceAccess {
		t.Fatalf("login must keep DEVICE_ACCESS event, got %q", c.Event)
	}
}
