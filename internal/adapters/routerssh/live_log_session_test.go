package routerssh_test

import (
	"context"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/testsupport/sshfixture"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

func apLogFixtureCommand(cmds *[]string) func(string) (string, bool) {
	return func(cmd string) (string, bool) {
		if cmd == deviceparse.LiveAPScript {
			return "L\t1\t2h\t8\t14\tAP-NORTE\t6.49.18\tSXT\tSER-AP\r\n", true
		}
		if !strings.Contains(cmd, "/log find") {
			return "", false
		}
		*cmds = append(*cmds, cmd)
		if len(*cmds) == 1 {
			return "C\t=nov/19/2026\t=10:00:00\t=-10800\n" +
				"L\t*10\t=09:59:00\t=interface,warning\t=ether1 excessive or late collision, link duplex mismatch?\n" +
				"Z\t1\t*10\tfalse\n", true
		}
		return "C\t=nov/19/2026\t=10:01:00\t=-10800\n" +
			"L\t*11\t=10:00:30\t=wireless,info\t=02:00:5E:00:00:21@wlan1: disconnected, extensive data loss, signal strength -78\n" +
			"Z\t1\t*11\tfalse\n", true
	}
}

func TestLiveAPReadsFullDeviceLogWithCursor(t *testing.T) {
	var cmds []string
	_, d := livePeer(t, sshfixture.Config{Command: apLogFixtureCommand(&cmds)})
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer session.Close()
	r1, f1 := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleAP})
	if f1 != pulse.ReadOK || r1.Log == nil || len(r1.Log.Lines) != 1 || r1.Log.MaxID != 0x10 {
		t.Fatalf("first AP read: fault=%s log=%+v", f1, r1.Log)
	}
	r2, f2 := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleAP})
	if f2 != pulse.ReadOK || r2.Log == nil || len(r2.Log.Lines) != 1 || r2.Log.MaxID != 0x11 {
		t.Fatalf("second AP read: fault=%s log=%+v", f2, r2.Log)
	}
	if len(cmds) != 2 || cmds[0] != deviceparse.DeviceLogCommand(0) || cmds[1] != deviceparse.DeviceLogCommand(0x10) {
		t.Fatalf("AP must use DeviceLogCommand with advancing cursor: got %d commands", len(cmds))
	}
}

func slowLogSessionConfig(logCalls *atomic.Int32) sshfixture.Config {
	return sshfixture.Config{
		Stream: func(cmd string, ch io.ReadWriteCloser) bool {
			if !strings.Contains(cmd, "/log find") || logCalls.Add(1) != 1 {
				return false
			}
			var buf [16]byte
			// ignored: waits until the client closes the timed-out log session channel.
			_, _ = ch.Read(buf[:])
			return true
		},
		Command: func(cmd string) (string, bool) {
			switch {
			case cmd == deviceparse.LiveConcentratorScript:
				return "L\t1\t1h\t17\t3\tCCR-V6\t6.49.18\tRB3011\tSER-V6\r\n", true
			case cmd == pppoeparse.PPPoECommand:
				return "H\t1\t0\t6.49.18\t1h\nZ\t0\tcomplete\t1h\n", true
			case cmd == pppoeparse.PulseCountersCommand:
				return "Z\t0\n", true
			case strings.Contains(cmd, "/log find"):
				return "C\t=nov/20/2026\t=12:00:00\t=-10800\n" +
					"L\t*7\t=11:59:00\t=interface,info\t=ether1 link up\n" +
					"Z\t1\t*7\tfalse\n", true
			}
			return "", false
		},
	}
}

func TestLiveLogSlowCommandClosesOnlySessionAndKeepsConnectionAlive(t *testing.T) {
	var logCalls atomic.Int32
	peer, d := livePeer(t, slowLogSessionConfig(&logCalls))
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer session.Close()

	slowCtx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	r1, f1 := session.Read(slowCtx, pulse.ReadTarget{ID: "dev-v6", Role: equipment.RoleConcentrator})
	if f1 != pulse.ReadOK || r1.CPU != 17 || r1.Observation == nil || r1.Log != nil {
		t.Fatalf("first read must keep CPU and PPP observation when log times out: fault=%s reading=%+v", f1, r1)
	}

	r2, f2 := session.Read(context.Background(), pulse.ReadTarget{ID: "dev-v6", Role: equipment.RoleConcentrator})
	if f2 != pulse.ReadOK || r2.CPU != 17 || r2.Observation == nil || r2.Log == nil || len(r2.Log.Lines) != 1 {
		t.Fatalf("second read must reuse the same connection and receive log: fault=%s reading=%+v", f2, r2)
	}
	if peer.Handshakes.Load() != 1 || peer.Auth.Load() != 1 {
		t.Fatalf("connection must stay open across log timeout: handshakes=%d auth=%d",
			peer.Handshakes.Load(), peer.Auth.Load())
	}
}

func TestLiveLogKeepsPartialRowsAndPausesAfterThreeEmptyTimeouts(t *testing.T) {
	for _, fixture := range []struct {
		name string
		open func(context.Context, equipment.Device, string, string) (pulse.ReadSession, pulse.ReadFault)
	}{
		{"standalone", routerssh.OpenLive},
		{"managed", func(ctx context.Context, d equipment.Device, user, password string) (pulse.ReadSession, pulse.ReadFault) {
			reg := routerssh.NewRegistry()
			t.Cleanup(reg.Close)
			return routerssh.OpenLiveWithRegistry(ctx, reg, d, user, password)
		}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			var calls atomic.Int32
			var reusedCursor atomic.Bool
			cfg := slowLogSessionConfig(&calls)
			cfg.Stream = partialAndEmptyLogStream(&calls, &reusedCursor)
			peer, d := livePeer(t, cfg)
			session, fault := fixture.open(context.Background(), d, "reader", sshfixture.Password)
			if fault != pulse.ReadOK {
				t.Fatal(fault)
			}
			defer session.Close()
			log := readSlowLogCycle(t, session)
			if log == nil || !log.Limited || log.MaxID != 7 || len(log.Lines) != 1 {
				t.Fatalf("timeout must retain only complete recent rows: %+v", log)
			}
			for range 3 {
				if log := readSlowLogCycle(t, session); log != nil {
					t.Fatalf("empty timeout produced a log: %+v", log)
				}
			}
			if log := readSlowLogCycle(t, session); log != nil || calls.Load() != 4 ||
				!reusedCursor.Load() || peer.Handshakes.Load() != 1 {
				t.Fatalf("pause or connection reuse failed: log=%+v attempts=%d cursor=%t handshakes=%d",
					log, calls.Load(), reusedCursor.Load(), peer.Handshakes.Load())
			}
		})
	}
}

func partialAndEmptyLogStream(calls *atomic.Int32, reusedCursor *atomic.Bool) func(string, io.ReadWriteCloser) bool {
	return func(cmd string, ch io.ReadWriteCloser) bool {
		if !strings.Contains(cmd, "/log find") {
			return false
		}
		if calls.Add(1) == 1 {
			// ignored: a failed write makes the assertion on retained rows fail.
			_, _ = io.WriteString(ch, "C\t=nov/20/2026\t=12:00:00\t=-10800\r\n"+
				"L\t*7\t=11:59:00\t=interface,info\t=ether1 link up\r\nL\t*6\t=11:58")
		} else if strings.Contains(cmd, "ppAfter 7;") {
			reusedCursor.Store(true)
		}
		// The channel has no stdin, so a read would return EOF before the deadline.
		time.Sleep(450 * time.Millisecond)
		return true
	}
}

func readSlowLogCycle(t *testing.T, session pulse.ReadSession) *equipment.DeviceLog {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	reading, fault := session.Read(ctx, pulse.ReadTarget{ID: "dev-v6", Role: equipment.RoleConcentrator})
	if fault != pulse.ReadOK || reading.CPU != 17 || reading.Observation == nil {
		t.Fatalf("a log timeout or pause must preserve the CPU and PPP reading: fault=%s reading=%+v", fault, reading)
	}
	return reading.Log
}
