package pppoeparse

import (
	"fmt"
	"infradesktop/internal/modules/equipment"
	"strings"
	"testing"
)

func TestFastBandCommandBuildsSinglePassWithoutMonitor(t *testing.T) {
	cmdAll, ok := BuildPPFastBandCommand(nil)
	if !ok || strings.Contains(cmdAll, "monitor") || !strings.Contains(cmdAll, "/ppp active print as-value where service=pppoe") {
		t.Fatalf("unexpected unfiltered fast band command: ok=%v cmd=%s", ok, cmdAll)
	}
	var small []equipment.PPRow
	for i := 0; i < 16; i++ {
		small = append(small, equipment.PPRow{Login: fmt.Sprintf("user-%02d", i)})
	}
	cmdPage, ok := BuildPPFastBandCommand(small)
	if !ok || !strings.Contains(cmdPage, `name="<pppoe-user-15>"`) || !strings.Contains(cmdPage, `name="user-15"`) {
		t.Fatalf("filtered page selection missing: ok=%v", ok)
	}
	for _, reserved := range []string{"name", "user", "profile", "ranges", "used", "running", "disabled"} {
		if strings.Contains(cmdPage, ":local "+reserved+" ") {
			t.Fatalf("RouterOS reserved variable collision: %s", reserved)
		}
	}
	var large []equipment.PPRow
	for i := 0; i < 200; i++ {
		large = append(large, equipment.PPRow{Login: fmt.Sprintf("user-%03d", i)})
	}
	if cmd200, ok := BuildPPFastBandCommand(large); !ok || strings.Contains(cmd200, `name="<pppoe-`) {
		t.Fatalf("expected 200-row command to avoid huge filter: ok=%v", ok)
	}
	var over []equipment.PPRow
	for i := 0; i <= equipment.PPPageTrafficRows; i++ {
		over = append(over, equipment.PPRow{Login: fmt.Sprintf("user-%04d", i)})
	}
	if _, ok := BuildPPFastBandCommand(over); ok {
		t.Fatal("rows bypassed PPPageTrafficRows limit")
	}
}

func TestFastBandParserParsesCountersAndMissing(t *testing.T) {
	transcript := "B\t1\t7.14.3\t2d1h1s\t12\n" +
		"C\t<pppoe-alice>\t12345\t67890\n" +
		"S\t*A\talice\t02:00:00:00:00:01\t198.51.100.1\t1h2m3s\n" +
		"S\t*B\tbob\t02:00:00:00:00:02\t198.51.100.2\t10m\n" +
		"Z\t2\tcomplete\t2d1h2s\n"
	tunnels, version, code := ParsePPBand(transcript)
	if code != equipment.OK || version != "7.14.3" || len(tunnels) != 2 {
		t.Fatalf("fast band parse failed: code=%s ver=%s len=%d", code, version, len(tunnels))
	}
	a := tunnels[0]
	if a.Name != "<pppoe-alice>" || a.RX == nil || *a.RX != 12345 || a.TX == nil || *a.TX != 67890 {
		t.Fatalf("unexpected counter values: %+v", a)
	}
	if a.RouterCPU == nil || *a.RouterCPU != 12 {
		t.Fatalf("unexpected cpu value: %+v", a.RouterCPU)
	}
	if tunnels[1].RX != nil || tunnels[1].TX != nil {
		t.Fatalf("missing counter row must stay nil: %+v", tunnels[1])
	}
}

func TestFastBandAssociatesRunningStaticInterfaceAndRejectsAmbiguity(t *testing.T) {
	const header = "B\t1\t6.49.23\t2d1h1s\t12\n"
	const alias = "C\tpppoe-in42\t123\t456\tfixture\n"
	const dynamic = "C\t<pppoe-fixture>\t42\t52\n"
	const session = "S\t*A\tfixture\t02:00:00:00:00:01\t192.0.2.1\t1h2m3s\n"
	const footer = "Z\t1\tcomplete\t2d1h2s\n"

	tunnels, version, code := ParsePPBand(header + alias + session + footer)
	if code != equipment.OK || version != "6.49.23" || len(tunnels) != 1 {
		t.Fatalf("invalid static sample: %s %s %d", code, version, len(tunnels))
	}
	reading := tunnels[0]
	if reading.Name != "pppoe-in42" || reading.RX == nil || *reading.RX != 123 ||
		reading.TX == nil || *reading.TX != 456 {
		t.Fatalf("missing actual interface counters: %+v", reading)
	}
	tunnels, version, code = ParsePPBand(header + alias + dynamic + session + footer)
	if code != equipment.OK || version != "6.49.23" || len(tunnels) != 1 || tunnels[0].RX != nil || tunnels[0].TX != nil {
		t.Fatalf("ambiguous interface counters were used: %s %+v", code, tunnels)
	}
}

func TestFastBandResolvesNumberedCountersOnlyWithCompleteEvidence(t *testing.T) {
	const header = "B\t1\t6.49.13\t2d1h1s\t12\t"
	const counter = "C\t<pppoe-fixture-1>\t123\t456\n"
	const session = "S\t*A\tfixture\t02:00:00:00:00:01\t192.0.2.1\t1h2m3s\n"
	const alternate = "S\t*B\tfixture-1\t02:00:00:00:00:02\t192.0.2.2\t1h2m3s\n"
	for _, tc := range []struct {
		name, coverage, sessions, footer string
		hasRates                         bool
	}{
		{"all sessions unique", "all", session, "Z\t1\tcomplete\t2d1h2s\n", true},
		{"filtered list", "selected", session, "Z\t1\tcomplete\t2d1h2s\n", false},
		{"canonical and suffix collide", "all", session + alternate, "Z\t2\tcomplete\t2d1h2s\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, version, code := ParsePPBand(header + tc.coverage + "\n" + counter + tc.sessions + tc.footer)
			if code != equipment.OK || version == "" || len(rows) == 0 {
				t.Fatalf("unexpected parse result: %s %s %d", code, version, len(rows))
			}
			if tc.hasRates && (rows[0].Name != "<pppoe-fixture-1>" || rows[0].RX == nil || *rows[0].RX != 123) {
				t.Fatalf("unique numbered counters missing: %+v", rows[0])
			}
			if !tc.hasRates {
				for _, row := range rows {
					if row.RX != nil || row.TX != nil {
						t.Fatalf("unproven association yielded counters: %+v", row)
					}
				}
			}
		})
	}
}
