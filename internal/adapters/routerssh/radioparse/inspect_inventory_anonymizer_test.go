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
