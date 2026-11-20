package routerssh_test

import (
	"context"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/testsupport/sshfixture"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLiveLogSessionResetsCursorAfterRouterReboot(t *testing.T) {
	var round atomic.Int32
	var sawReset atomic.Bool
	_, d := livePeer(t, sshfixture.Config{Command: rebootLogCommandHandler(&round, &sawReset)})
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer session.Close()
	first, f1 := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator})
	if f1 != pulse.ReadOK || first.Serial != "SER123" || first.Log == nil || first.Log.MaxID != 0x1A2B {
		t.Fatalf("first read: fault=%s reading=%+v", f1, first)
	}
	second, f2 := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator})
	if f2 != pulse.ReadOK || !sawReset.Load() || second.Log == nil || len(second.Log.Lines) != 1 || second.Log.MaxID != 2 {
		t.Fatalf("reboot recovery read: fault=%s reset=%v log=%+v", f2, sawReset.Load(), second.Log)
	}
}

func rebootLogCommandHandler(round *atomic.Int32, sawReset *atomic.Bool) func(string) (string, bool) {
	return func(cmd string) (string, bool) {
		switch {
		case cmd == deviceparse.LiveConcentratorScript:
			return "L\t1\t1h\t5\t2\tCCR-1\t7.14.3\tRB4011\tSER123\r\n", true
		case cmd == pppoeparse.PPPoECommand:
			return "H\t1\t0\t7.14.3\t1h\nZ\t0\tcomplete\t1h\n", true
		case cmd == pppoeparse.PulseCountersCommand:
			return "Z\t0\n", true
		case strings.Contains(cmd, "/log find"):
			return rebootLogReply(cmd, round, sawReset), true
		}
		return "", false
	}
}

func rebootLogReply(cmd string, round *atomic.Int32, sawReset *atomic.Bool) string {
	if round.Add(1) == 1 {
		return "C\t=2026-11-19\t=12:00:00\t=-10800\n" +
			"L\t*1A2B\t=11:59:00\t=interface,info\t=ether7 link down\n" +
			"Z\t1\t*1A2B\tfalse\n"
	}
	if strings.Contains(cmd, "ppAfter 6699") {
		return "C\t=2026-11-19\t=12:01:00\t=-10800\nZ\t0\t*2\tfalse\n"
	}
	sawReset.Store(true)
	return "C\t=2026-11-19\t=12:01:00\t=-10800\n" +
		"L\t*2\t=12:00:30\t=interface,info\t=ether7 link up (speed 1G, full duplex)\n" +
		"Z\t1\t*2\tfalse\n"
}

func TestLiveLogFailureAndLimitPreserveReadingCycle(t *testing.T) {
	cases := []struct {
		name      string
		logOutput string
		wantNil   bool
		wantLim   bool
	}{
		{"invalid_log_keeps_cycle", "garbage\n", true, false},
		{"missing_clock_keeps_cycle", "L\t*1\t=12:00:00\t=interface,info\t=ether7 link down\nZ\t1\t*1\tfalse\n", true, false},
		{"limited_log_flagged", "C\t=2026-11-19\t=12:00:00\t=-10800\n" +
			"L\t*5\t=11:59:00\t=interface,info\t=ether7 link down\nZ\t1\t*5\ttrue\n", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, d := livePeer(t, sshfixture.Config{Command: func(cmd string) (string, bool) {
				switch {
				case cmd == deviceparse.LiveConcentratorScript:
					return "L\t1\t1h\t12\t4\tCCR-1\t7.14.3\tRB4011\tSER1\r\n", true
				case cmd == pppoeparse.PPPoECommand:
					return "H\t1\t0\t7.14.3\t1h\nZ\t0\tcomplete\t1h\n", true
				case cmd == pppoeparse.PulseCountersCommand:
					return "Z\t0\n", true
				case strings.Contains(cmd, "/log find"):
					return tc.logOutput, true
				}
				return "", false
			}})
			session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
			if fault != pulse.ReadOK {
				t.Fatal(fault)
			}
			defer session.Close()
			reading, fault := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator})
			if fault != pulse.ReadOK || reading.CPU != 12 || reading.Observation == nil {
				t.Fatalf("cycle lost on log outcome: fault=%s reading=%+v", fault, reading)
			}
			if (reading.Log == nil) != tc.wantNil {
				t.Fatalf("log nil=%v, want %v", reading.Log == nil, tc.wantNil)
			}
			if !tc.wantNil && reading.Log.Limited != tc.wantLim {
				t.Fatalf("limited=%v, want %v", reading.Log.Limited, tc.wantLim)
			}
		})
	}
}
