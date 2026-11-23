package ipc

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
)

func newInspectFixture(t *testing.T) *inspectFixture {
	t.Helper()
	return newInspectFixtureWithSSH(t, sshfixture.Config{Family: "v6"})
}

func TestInspectorProbesWithVaultAndExistingSSHConnection(t *testing.T) {
	fx := newInspectFixtureWithSSH(t, sshfixture.Config{Family: "v6", Command: func(command string) (string, bool) {
		switch command {
		case "/system identity print":
			return "name: Identidade privada de teste\n", true
		case "/system resource print":
			return "cpu-load: 13%\n", true
		default:
			return "", false
		}
	}})
	ctx := context.Background()
	client := NewInspectReadOnlyClient(fx.runtimeDir, fx.sessionDir, uint32(os.Getuid()))
	if _, c := client.Probe(ctx, fx.concID, "identity"); c != foundation.Unauthenticated {
		t.Fatalf("probe without a terminal session: %s", c)
	}
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	active, c := client.Status(ctx)
	if c != foundation.OK || !active.Authenticated {
		t.Fatalf("terminal session unavailable in read-only client: %s", c)
	}
	assertValidProbeCatalog(t, fx, client)
	assertInspectProbeReusesConnection(t, fx, client)
}

func assertValidProbeCatalog(t *testing.T, fx *inspectFixture, client *InspectClient) {
	t.Helper()
	ctx := context.Background()
	peer := fx.remote.peer
	before := peer.Commands.Load()
	probes, code := client.Probe(ctx, fx.concID, "invalid-command")
	if code != foundation.Invalid || !slices.Contains(probes.Available, "resource") || peer.Commands.Load() != before {
		t.Fatalf("invalid probe accepted: %s, %v", code, probes.Available)
	}
	first, code := client.Probe(ctx, fx.concID, "identity")
	if code != foundation.OK || first.ProbeResult == nil || first.Code != equipment.OK ||
		first.Bytes == 0 || first.FirstByteMS == nil || !strings.Contains(first.Text, "name: nome") {
		t.Fatalf("invalid probe result: %+v (%s)", first.ProbeResult, code)
	}
}

func assertInspectProbeReusesConnection(t *testing.T, fx *inspectFixture, client *InspectClient) {
	t.Helper()
	ctx := context.Background()
	peer := fx.remote.peer
	before, connections := peer.Handshakes.Load(), peer.ActiveConnections()
	snapshot, code := client.SSH(ctx, fx.concID)
	if code != foundation.OK || snapshot.LastCode != equipment.OK || snapshot.KEX == "" || snapshot.HostKey == "" ||
		snapshot.ReadCipher == "" || snapshot.KeyBits == 0 || !strings.HasSuffix(snapshot.Fingerprint, "****") {
		t.Fatalf("incomplete negotiated SSH metadata: %+v (%s)", snapshot, code)
	}
	if peer.Handshakes.Load() != before {
		t.Fatal("metadata lookup opened a connection")
	}
	report, code := client.Probe(ctx, fx.concID, "resource")
	if code != foundation.OK || report.ProbeResult == nil || report.Code != equipment.OK || report.TotalMS < 1400 {
		t.Fatalf("cooldown and resource result: %+v (%s)", report.ProbeResult, code)
	}
	if peer.Handshakes.Load() != before || peer.ActiveConnections() != connections {
		t.Fatalf("probe opened a parallel SSH connection, handshakes=%d before=%d active=%d",
			peer.Handshakes.Load(), before, peer.ActiveConnections())
	}
}
