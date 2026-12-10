package routerssh_test

import (
	"bytes"
	"context"
	"fmt"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/testsupport/sshfixture"
	"log"
	"strings"
	"testing"
	"time"
)

func livePeer(t *testing.T, cfg sshfixture.Config) (*sshfixture.Server, equipment.Device) {
	t.Helper()
	peer, err := sshfixture.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(peer.Close)
	return peer, equipment.Device{Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()}
}
func TestLiveReusesConnectionAndCountsBothRoles(t *testing.T) {
	for _, role := range []equipment.Role{equipment.RoleConcentrator, equipment.RoleAP} {
		t.Run(string(role), func(t *testing.T) {
			command := deviceparse.LiveConcentratorScript
			if role == equipment.RoleAP {
				command = deviceparse.LiveAPScript
			}
			peer, d := livePeer(t, sshfixture.Config{Command: liveReuseCommandHandler(command)})
			session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
			if fault != pulse.ReadOK {
				t.Fatal(fault)
			}
			defer session.Close()
			for range 3 {
				reading, fault := session.Read(context.Background(), pulse.ReadTarget{Role: role})
				if !validLiveFixtureReading(reading, fault) || reading.CPU != 99 ||
					reading.Clients != 1234 || reading.Uptime != 26*time.Hour+3*time.Minute+4*time.Second {
					t.Fatal(reading, fault)
				}
			}
			want := map[equipment.Role]int32{equipment.RoleConcentrator: 18, equipment.RoleAP: 15}[role]
			if peer.Auth.Load() != 1 || peer.Handshakes.Load() != 1 || peer.Commands.Load() != want {
				t.Fatalf("connection not reused: auth=%d hs=%d cmds=%d want=%d",
					peer.Auth.Load(), peer.Handshakes.Load(), peer.Commands.Load(), want)
			}
		})
	}
}

func liveReuseCommandHandler(expected string) func(string) (string, bool) {
	return func(cmd string) (string, bool) {
		switch {
		case cmd == pppoeparse.PPPoECommand:
			return "H\t1\t0\t7.14.3\t1d2h3m4s\nZ\t0\tcomplete\t1d2h3m4s\n", true
		case cmd == pppoeparse.PulseCountersCommand:
			return "Z\t0\n", true
		case strings.Contains(cmd, "/log find"):
			return "C\t=2026-11-19\t=12:00:00\t=-10800\nZ\t0\t*0\tfalse\n", true
		case cmd == expected:
			return "L\t1\t1d2h3m4s\t99\t1234\tCCR-RENAMED\r\n", true
		default:
			return "invalid command", true
		}
	}
}
func TestLiveChangedKeySendsNoPassword(t *testing.T) {
	peer, d := livePeer(t, sshfixture.Config{})
	d.Fingerprint = "SHA256:untrusted"
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if session != nil || fault != pulse.ReadKeyChanged || peer.Auth.Load() != 0 {
		t.Fatalf("session=%v fault=%s passwords=%d", session != nil, fault, peer.Auth.Load())
	}
}
func TestLiveRefusedPasswordIsClassified(t *testing.T) {
	peer, d := livePeer(t, sshfixture.Config{Mode: "auth"})
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if session != nil || fault != pulse.ReadRefused || peer.Auth.Load() != 1 {
		t.Fatal("refusal misclassified", fault)
	}
}
func TestLiveInvalidOutputLosesConnectionAndLogsInvalidResponse(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	for _, output := range []string{"L\t1\tbad\t7\t2\n", "L\t1\t1h\t101\t2\n", "L\t1\t1h\t7\t-1\n",
		"L\t1\t1h\t7\t2\nL\t1\t1h\t7\t2\n", strings.Repeat("x", 4097)} {
		t.Run(output[:min(len(output), 20)], func(t *testing.T) {
			logs.Reset()
			_, d := livePeer(t, sshfixture.Config{Command: func(string) (string, bool) { return output, true }})
			session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
			if fault != pulse.ReadOK {
				t.Fatal(fault)
			}
			defer session.Close()
			_, fault = session.Read(context.Background(), pulse.ReadTarget{ID: "dev-invalid", Role: equipment.RoleConcentrator})
			if fault != pulse.ReadLost {
				t.Fatal("invalid data accepted", fault)
			}
			logged := logs.String()
			if !strings.Contains(logged, "resposta inválida") || strings.Contains(logged, "conexão perdida") {
				t.Fatalf("expected 'resposta inválida' (not 'conexão perdida') in service log, got: %q", logged)
			}
		})
	}
	logs.Reset()
	peer, d := livePeer(t, sshfixture.Config{})
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer session.Close()
	peer.Close()
	_, fault = session.Read(context.Background(), pulse.ReadTarget{ID: "dev-dropped", Role: equipment.RoleConcentrator})
	if fault != pulse.ReadLost {
		t.Fatalf("expected ReadLost on dropped transport, got %s", fault)
	}
	if !strings.Contains(logs.String(), "conexão perdida") || strings.Contains(logs.String(), "resposta inválida") {
		t.Fatalf("expected 'conexão perdida' on dropped SSH transport, got: %q", logs.String())
	}
}
func TestLiveAndManualReadsUseIndependentConnections(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	// ignored: Only the SQL error is consumed; the result carries no required domain value.
	_, d := livePeer(t, sshfixture.Config{Family: "v6", Command: func(command string) (string, bool) {
		if command == pppoeparse.PPPoECommand {
			return "H\t1\t0\t6.49.18\t1h\nZ\t0\tcomplete\t1h\n", true
		}
		if command == pppoeparse.PulseCountersCommand {
			return "Z\t0\n", true
		}
		if strings.Contains(command, "/log find") {
			return "C\t=2026-11-19\t=12:00:00\t=-10800\nZ\t0\t*0\tfalse\n", true
		}
		if !strings.Contains(command, `:put ("L\t1\t"`) {
			return "", false
		}
		close(started)
		<-release
		return "L\t1\t1h\t7\t9\n", true
	}})
	session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
	if fault != pulse.ReadOK {
		close(release)
		t.Fatal(fault)
	}
	defer session.Close()
	done := make(chan pulse.ReadFault, 1)
	go func() {
		_, fault := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator})
		done <- fault
	}()
	<-started
	observation, code := (routerssh.Adapter{}).Query(context.Background(), d, "reader", sshfixture.Password,
		func() equipment.Code { return equipment.OK })
	close(release)
	if code != equipment.OK || observation == nil {
		t.Fatal("manual read interrupted by collector", code)
	}
	if fault := <-done; fault != pulse.ReadOK {
		t.Fatal("collector interrupted by manual read", fault)
	}
}
func TestLiveReadsRouterOSUptimeWithAnyLineEnding(t *testing.T) {
	for _, ending := range []string{"", "\n", "\r", "\r\n", "\r\n\r\n"} {
		t.Run(fmt.Sprintf("ending_%q", ending), func(t *testing.T) {
			// ignored: Only the SQL error is consumed; the result carries no required domain value.
			_, d := livePeer(t, sshfixture.Config{Command: func(cmd string) (string, bool) {
				if cmd == pppoeparse.PPPoECommand {
					return "H\t1\t0\t7.14.3\t24w3d09:30:59\nZ\t0\tcomplete\t24w3d09:30:59\n", true
				}
				if cmd == pppoeparse.PulseCountersCommand {
					return "Z\t0\n", true
				}
				return "L\t1\t24w3d09:30:59\t1\t6" + ending, true
			}})
			session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
			if fault != pulse.ReadOK {
				t.Fatal(fault)
			}
			defer session.Close()
			reading, fault := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator})
			wantUptime := (24*7+3)*24*time.Hour + 9*time.Hour + 30*time.Minute + 59*time.Second
			if fault != pulse.ReadOK || reading.CPU != 1 || reading.Clients != 6 || reading.Uptime != wantUptime {
				t.Fatalf("reading=%+v fault=%s want uptime=%s", reading, fault, wantUptime)
			}
		})
	}
}

func validLiveFixtureReading(reading pulse.Reading, fault pulse.ReadFault) bool {
	return fault == pulse.ReadOK && reading.Identity == "CCR-RENAMED"
}

func TestLiveConcentratorKeepsDeviceReadingWhenSessionsFail(t *testing.T) {
	for name, fail := range map[string]string{"lista": pppoeparse.PPPoECommand, "contadores": pppoeparse.PulseCountersCommand} {
		t.Run(name, func(t *testing.T) {
			_, d := livePeer(t, sshfixture.Config{Command: func(cmd string) (string, bool) {
				switch {
				case cmd == fail:
					return "garbage\n", true
				case cmd == pppoeparse.PPPoECommand:
					return "H\t1\t0\t7.14.3\t1h\nZ\t0\tcomplete\t1h\n", true
				case cmd == pppoeparse.PulseCountersCommand:
					return "Z\t0\n", true
				case strings.Contains(cmd, "/log find"):
					return "C\t=2026-11-19\t=12:00:00\t=-10800\nZ\t0\t*0\tfalse\n", true
				case strings.Contains(cmd, `:put ("L\t1\t"`):
					return "L\t1\t1h\t42\t7\tCCR\r\n", true
				}
				return "", false
			}})
			session, fault := routerssh.OpenLive(context.Background(), d, "reader", sshfixture.Password)
			if fault != pulse.ReadOK {
				t.Fatal(fault)
			}
			defer session.Close()
			reading, fault := session.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator})
			if fault != pulse.ReadOK || reading.CPU != 42 || reading.Clients != 7 || reading.Tunnels != nil {
				t.Fatal("device reading must survive a failed session read", fault, reading)
			}
			if (fail == pppoeparse.PPPoECommand) != (reading.Observation == nil) {
				t.Fatal("only a failed list drops the observation", reading.Observation)
			}
		})
	}
}
