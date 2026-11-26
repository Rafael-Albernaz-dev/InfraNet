package deviceparse

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestConcentratorRadiusUsesStableIDsAndKeepsOnlyCredentialPresence(t *testing.T) {
	raw := "server-ids=*A;*D\n" +
		"0 X address=192.0.2.2 called-id=station secret=\"fake-credential\"\n" +
		"1 address=192.0.2.3 secret=\"\"\n"
	config, code := ParseConcentratorOutput("radius-config-list", raw, time.Time{})
	if code != equipment.OK || len(config) != 2 {
		t.Fatalf("configuration: %s", code)
	}
	got, code := ParseConcentratorOutput("radius-live", "server-id=*D\nrequests: 9\nserver-id=*A\nrequests: 2\n", time.Time{})
	if code != equipment.OK || len(got) != 2 || config[0].RowID != got[1].RowID || config[1].RowID != got[0].RowID {
		t.Fatal("monitor results must join by identity even when ordering changes")
	}
	first, second := config[0].Conc.Fields, config[1].Conc.Fields
	if first["radius-auth-configured"] != "yes" || second["radius-auth-configured"] != "no" ||
		first["disabled"] != "yes" || first["number"] != "0" || first["called-id"] != "station" {
		t.Fatal("missing safe RADIUS table fields")
	}
	body, err := json.Marshal(config)
	if err != nil || strings.Contains(string(body), "secret") || strings.Contains(string(body), "fake-credential") {
		t.Fatal("unsafe RADIUS payload")
	}
}

func TestConcentratorNTPKeepsFieldsReportedByEachClient(t *testing.T) {
	for _, run := range []struct{ input, key, value string }{
		{"last-update-from: 192.0.2.4\nlast-update-before: 5s\nlast-adjustment: -200 us\n", "last-adjustment", "-200 us"},
		{"status: synchronized\nsynced-server: 192.0.2.4\nsynced-stratum: 3\nsystem-offset: -2 ms\nfreq-drift: 3 ppm\n",
			"freq-drift", "3 ppm"},
	} {
		rows, code := ParseConcentratorOutput("ntp", run.input, time.Time{})
		if code != equipment.OK || len(rows) != 1 || rows[0].Conc.Fields[run.key] != run.value {
			t.Fatal("WinBox NTP field missing", run.key)
		}
	}
}
