package deviceparse_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func TestConcentratorFirewallParsesStructuredCounterRows(t *testing.T) {
	raw, err := os.ReadFile("testdata/concentrator_firewall_filter.golden")
	if err != nil {
		t.Fatal(err)
	}
	rows, code := deviceparse.ParseConcentratorOutput("firewall-filter", string(raw), time.Time{})
	if code != equipment.OK || len(rows) != 3 {
		t.Fatalf("read=%s, rows=%d", code, len(rows))
	}
	got := rows[0].Conc.Fields
	if got["disabled"] != "no" || got["chain"] != "forward" || got["action"] != "passthrough" ||
		got["bytes"] != "120356889" || got["packets"] != "2242" {
		t.Fatalf("counters missing: %v", got)
	}
	if got := rows[1].Conc.Fields; got["disabled"] != "yes" || got["packets"] != "0" || got["comment"] != "regra de teste" {
		t.Fatalf("disabled rule or zero counter missing: %v", got)
	}
	if got := rows[2].Conc.Fields; got["action"] != "drop" || got["bytes"] != "12456" {
		t.Fatalf("drop counters missing: %v", got)
	}
}

func TestConcentratorFirewallCombinesCountersAndRuleDetailsByID(t *testing.T) {
	data, err := os.ReadFile("testdata/concentrator_firewall_filter.golden")
	if err != nil {
		t.Fatal(err)
	}
	raw := string(data)
	rows, cpu, code := deviceparse.ParseConcentratorFirewallSample("firewall-filter", raw)
	if code != equipment.OK || len(rows) != 3 || cpu.Before == nil || cpu.After == nil || *cpu.Before != 2 || *cpu.After != 3 {
		t.Fatalf("expected 3 verified rules with both CPU samples: code=%s rows=%d stage=%s", code, len(rows), cpu.FailedAt)
	}
	rule := rows[1]
	if rule.RowID != "*20" || rule.Conc.Fields["src-address"] != "192.0.2.0/24" || rule.Conc.Fields["dst-port"] != "443" {
		t.Fatalf("rule did not retain its own configuration: %v", rule.Conc.Fields)
	}
	if got := rows[2].Conc.Fields["comment"]; got != "marcação\nCONC-FIREWALL-END" {
		t.Fatalf("multiline comment changed: %q", got)
	}
}

func TestConcentratorFirewallRejectsIncompleteSamples(t *testing.T) {
	data, err := os.ReadFile("testdata/concentrator_firewall_filter.golden")
	if err != nil {
		t.Fatal(err)
	}
	raw := string(data)
	for _, tc := range []struct{ name, sample, stage string }{
		{"truncated output", strings.TrimSuffix(raw, "CONC-FIREWALL-DONE\n"), "end"},
		{"incorrect byte count", strings.Replace(raw, "chain\t7\tforward|", "chain\t6\tforward|", 1), "stats"},
		{"duplicate id", strings.Replace(raw, "C\t*2\n", "C\t*20\n", 1), "config"},
		{"invalid disabled id", strings.Replace(raw, "X\t*20\n", "X\t20\n", 1), "disabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, cpu, code := deviceparse.ParseConcentratorFirewallSample("firewall-filter", tc.sample)
			if code != equipment.Partial || len(rows) != 0 || cpu.FailedAt != tc.stage {
				t.Fatalf("invalid sample: code=%s, rows=%d, stage=%s", code, len(rows), cpu.FailedAt)
			}
		})
	}
}
