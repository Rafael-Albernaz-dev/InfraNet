package pppoeparse

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPingWindowParsesRealRouterOSRows(t *testing.T) {
	cases := []struct {
		golden  string
		address string
		rtts    []time.Duration
	}{
		{"ping_window_v6_real_sanitized.txt", "198.51.100.31",
			[]time.Duration{3 * time.Millisecond, 5 * time.Millisecond, time.Millisecond}},
		{"ping_window_v7_real_sanitized.txt", "198.51.100.7", []time.Duration{
			24388 * time.Microsecond, 1110 * time.Microsecond, 68472 * time.Microsecond,
			140814 * time.Microsecond, 730 * time.Microsecond, 0, 804 * time.Microsecond,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.golden, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", tc.golden))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if lines[0] != "SEQ HOST SIZE TTL TIME STATUS" || len(lines)-1 != len(tc.rtts) {
				t.Fatal("expected the RouterOS header and one line per probe")
			}
			for seq, line := range lines[1:] {
				probe, ok := ParsePingWindowLine(line, tc.address)
				if !ok || probe.Sequence != seq {
					t.Fatalf("expected probe %d to parse, got %+v", seq, probe)
				}
				want := tc.rtts[seq]
				if want == 0 {
					if probe.Status != "timeout" || probe.RTT != nil {
						t.Fatalf("expected probe %d to time out without RTT, got %+v", seq, probe)
					}
				} else if probe.Status != "" || probe.RTT == nil || time.Duration(*probe.RTT) != want {
					t.Fatalf("expected reply %d with RTT %s, got %+v", seq, want, probe)
				}
			}
		})
	}
}
