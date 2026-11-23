package routerssh_test

import (
	"bytes"
	"context"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/testsupport/sshfixture"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAPPingWindowStreamsWithoutFixedCountOrConcentratorPrelude(t *testing.T) {
	const expected = "/ping address=198.51.100.1 interval=1s"
	peer, err := sshfixture.Start(sshfixture.Config{Command: func(command string) (string, bool) {
		if command != expected {
			t.Errorf("unexpected AP command: %s", command)
			return "", false
		}
		return "SEQ HOST SIZE TTL TIME STATUS\n0 198.51.100.1 56 64 3ms\n" +
			"1 198.51.100.1 56 64 5ms\n2 198.51.100.1 56 64 7ms\n3 198.51.100.1 56 64 9ms\n", true
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	target := pingTarget("6")
	target.FromAP = true
	result, code := (routerssh.Adapter{}).ReadPP(context.Background(), equipment.PPReadRequest{
		Device: equipment.Device{Role: equipment.RoleAP, Address: "127.0.0.1",
			Port: peer.Port(), Fingerprint: peer.Fingerprint()},
		User: "reader", Secret: sshfixture.Password, Scope: equipment.PingWindowScope,
		Target: &equipment.PPReadTarget{Ping: target}, Check: func() equipment.Code { return equipment.OK },
	})
	const summary = "sent=4 received=4 packet-loss=0.0% min-rtt=3ms avg-rtt=6ms max-rtt=9ms"
	if code != equipment.OK || result == nil || result.PingSummary != summary {
		t.Fatalf("unexpected AP ping: %s %+v", code, result)
	}
	if peer.Auth.Load() != 1 || peer.Commands.Load() != 1 {
		t.Fatal("expected one SSH authentication and one ping command", peer.Auth.Load(), peer.Commands.Load())
	}
}

func TestPingWindowStreamsUntilCancelClosesSSHChannel(t *testing.T) {
	closed := make(chan struct{})
	published := make(chan string, 2)
	peer, err := sshfixture.Start(sshfixture.Config{Stream: func(command string, ch io.ReadWriteCloser) bool {
		if !strings.Contains(command, "/ping address=198.51.100.1") {
			return false
		}
		if strings.Contains(command, "count=") {
			t.Error("finite count in window command")
		}
		if _, err := io.WriteString(ch, "SEQ HOST SIZE TTL TIME STATUS\n0 198.51.100.1 56 64 3ms\n"); err != nil {
			t.Error(err)
		}
		_, err := io.Copy(io.Discard, ch)
		if err != nil {
			t.Error(err)
		}
		close(closed)
		return true
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan equipment.Code, 1)
	go func() {
		_, code := (routerssh.Adapter{}).ReadPP(ctx, equipment.PPReadRequest{
			Device: equipment.Device{Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()},
			User:   "reader", Secret: sshfixture.Password, Scope: equipment.PingWindowScope,
			Target: &equipment.PPReadTarget{Ping: pingTarget("v7")}, Check: func() equipment.Code { return equipment.OK },
			Publish: func(result *equipment.PPReadResult) equipment.Code {
				published <- result.PingSummary
				return equipment.OK
			},
		})
		done <- code
	}()
	select {
	case summary := <-published:
		if !strings.Contains(summary, "sent=1 received=1 packet-loss=0.0%") {
			t.Fatal(summary)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no incremental publication while channel open")
	}
	cancel()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("remote channel still running")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("adapter did not return")
	}
	if peer.Auth.Load() != 1 || peer.Commands.Load() != 2 {
		t.Fatal("expected one SSH and prelude plus ping", peer.Auth.Load(), peer.Commands.Load())
	}
}

func TestPingWindowTimeoutGoldenRetainsSessionLossAndSummary(t *testing.T) {
	body, err := os.ReadFile("testdata/ping-window-timeout.txt")
	if err != nil {
		t.Fatal(err)
	}
	window := pppoe.PingWindow{Started: time.Now()}
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n")[1:5] {
		probe, ok := pppoeparse.ParsePingWindowLine(line, "198.51.100.1")
		if !ok || window.Add(line, probe) != equipment.OK {
			t.Fatal("rejected synthetic RouterOS line", line)
		}
	}
	result := window.Result(time.Now())
	if len(result.Rows) != 4 || !strings.HasSuffix(result.Rows[3].Value, "timeout") ||
		result.PingSummary != "sent=4 received=2 packet-loss=50.0% min-rtt=3ms avg-rtt=5ms max-rtt=7ms" {
		t.Fatal(result)
	}
}

func TestPingWindowRefusesUnsafeContextBeforeStartingPing(t *testing.T) {
	for _, counts := range []string{"1\t0\t0", "0\t1\t0", "0\t0\t1"} {
		peer, err := sshfixture.Start(sshfixture.Config{Command: func(command string) (string, bool) {
			if command == pppoeparse.PDPingContextV7 {
				return "C\tv7\t" + counts + "\n", true
			}
			t.Error("unsafe context reached ping")
			return "", false
		}})
		if err != nil {
			t.Fatal(err)
		}
		_, code := (routerssh.Adapter{}).ReadPP(context.Background(), equipment.PPReadRequest{
			Device: equipment.Device{Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()},
			User:   "reader", Secret: sshfixture.Password, Scope: equipment.PingWindowScope,
			Target: &equipment.PPReadTarget{Ping: pingTarget("v7")}, Check: func() equipment.Code { return equipment.OK },
		})
		peer.Close()
		if code != "PING_CONTEXT_UNAVAILABLE" || peer.Commands.Load() != 1 {
			t.Fatal(code, peer.Commands.Load())
		}
	}
}

func TestPingWindowReconnectedLoginLogsReasonAndReturnsSessionChanged(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	prev := log.Writer()
	log.SetOutput(&syncPingTestLogWriter{mu: &mu, buf: &buf})
	defer log.SetOutput(prev)

	peer, err := sshfixture.Start(sshfixture.Config{
		Command: func(command string) (string, bool) {
			if command == pppoeparse.PDPingContextV7 {
				return "C\tv7\t0\t0\t0\n", true
			}
			return "", false
		},
		Stream: func(command string, ch io.ReadWriteCloser) bool {
			if !strings.Contains(command, `count-only where name="reader" and address=198.51.100.1`) {
				return false
			}
			_, _ = io.WriteString(ch, "E\tsession\n")
			return true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	_, code := (routerssh.Adapter{}).ReadPP(context.Background(), equipment.PPReadRequest{
		Device: equipment.Device{ID: "dev-ping", Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()},
		User:   "reader", Secret: sshfixture.Password, Scope: equipment.PingWindowScope,
		Target: &equipment.PPReadTarget{Ping: pingTarget("v7")}, Check: func() equipment.Code { return equipment.OK },
	})
	if code != "PING_SESSION_CHANGED" {
		t.Fatalf("expected PING_SESSION_CHANGED when login moved to another IP, got %s", code)
	}
	mu.Lock()
	logged := buf.String()
	mu.Unlock()
	if !strings.Contains(logged, "routerssh ping event=refused device=dev-ping reason=session") {
		t.Fatalf("missing journal refusal reason in %q", logged)
	}
}

type syncPingTestLogWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w *syncPingTestLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func TestPingWindowSkipsUnknownLinesWithSanitizedShapeAndPublishesReplies(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	prev := log.Writer()
	log.SetOutput(&syncPingTestLogWriter{mu: &mu, buf: &buf})
	defer log.SetOutput(prev)

	longUnknown := "banner user=reader host=198.51.100.1 seq=12345 " + strings.Repeat("x", 80)
	peer, err := sshfixture.Start(sshfixture.Config{
		Command: func(command string) (string, bool) {
			if command == pppoeparse.PDPingContextV7 {
				return "C\tv7\t0\t0\t0\n", true
			}
			if strings.Contains(command, "/ping address=198.51.100.1") {
				return "SEQ HOST SIZE TTL TIME STATUS\nColumns:\n0 198.51.100.1 56 64 3ms\n" +
					longUnknown + "\n1 198.51.100.1 56 64 5ms\n", true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	var latest *equipment.PPReadResult
	res, code := (routerssh.Adapter{}).ReadPP(context.Background(), equipment.PPReadRequest{
		Device: equipment.Device{ID: "dev-ping", Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()},
		User:   "reader", Secret: sshfixture.Password, Scope: equipment.PingWindowScope,
		Target: &equipment.PPReadTarget{Ping: pingTarget("v7")}, Check: func() equipment.Code { return equipment.OK },
		Publish: func(result *equipment.PPReadResult) equipment.Code {
			latest = result
			return equipment.OK
		},
	})
	if code != equipment.OK || res == nil || len(res.Rows) != 2 || latest == nil || len(latest.Rows) != 2 {
		t.Fatalf("expected 2 published replies despite skipped lines, got code=%s res=%+v", code, res)
	}
	mu.Lock()
	logged := buf.String()
	mu.Unlock()
	assertPingSkippedLog(t, logged)
}

func assertPingSkippedLog(t *testing.T, logged string) {
	t.Helper()
	if !strings.Contains(logged, "routerssh ping event=line_skipped device=dev-ping fields=1 shape=Columns:") {
		t.Fatalf("missing 1-field skipped log in %q", logged)
	}
	if !strings.Contains(logged, "shape=banner user=<login> host=A.B.C.D seq=99999 ") {
		t.Fatalf("missing sanitized shape in %q", logged)
	}
	if strings.Contains(logged, "reader") || strings.Contains(logged, "198.51.100.1") || strings.Contains(logged, "12345") {
		t.Fatalf("sensitive login/IP/digits leaked in %q", logged)
	}
	for _, line := range strings.Split(strings.TrimSpace(logged), "\n") {
		if idx := strings.Index(line, "shape="); idx >= 0 {
			shape := line[idx+len("shape="):]
			if len([]rune(shape)) > 80 {
				t.Fatalf("shape exceeded 80 chars (%d): %q", len([]rune(shape)), shape)
			}
		}
	}
}

func TestPingWindowEndsPartialWhenOnlyUnknownLinesArrive(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	prev := log.Writer()
	log.SetOutput(&syncPingTestLogWriter{mu: &mu, buf: &buf})
	defer log.SetOutput(prev)

	peer, err := sshfixture.Start(sshfixture.Config{
		Command: func(command string) (string, bool) {
			if command == pppoeparse.PDPingContextV7 {
				return "C\tv7\t0\t0\t0\n", true
			}
			if strings.Contains(command, "/ping address=198.51.100.1") {
				return "Columns:\nunknown_line_1\n", true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	res, code := (routerssh.Adapter{}).ReadPP(context.Background(), equipment.PPReadRequest{
		Device: equipment.Device{ID: "dev-ping", Address: "127.0.0.1", Port: peer.Port(), Fingerprint: peer.Fingerprint()},
		User:   "reader", Secret: sshfixture.Password, Scope: equipment.PingWindowScope,
		Target: &equipment.PPReadTarget{Ping: pingTarget("v7")}, Check: func() equipment.Code { return equipment.OK },
	})
	if code != equipment.Partial || res == nil || len(res.Rows) != 0 {
		t.Fatalf("expected Partial with 0 rows when only unknown lines arrive, got code=%s res=%+v", code, res)
	}
}
