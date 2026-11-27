package ipc

import (
	"context"
	"testing"

	"infradesktop/internal/modules/foundation"
)

func TestInspectorExecRejectsWriteBeforeItReachesSSH(t *testing.T) {
	f := newInspectFixture(t)
	ctx := context.Background()
	if code := f.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	peer := f.remote.peer
	before, auth := peer.Commands.Load(), peer.Auth.Load()
	for _, command := range []string{"/system reboot", "/user set admin password=test", "/system resource print\n/system reboot"} {
		result, code := f.inspector.Exec(ctx, f.concID, command)
		if code != foundation.OK || result.ProbeResult == nil || string(result.Code) != "BLOCKED" {
			t.Fatalf("write wasn't blocked: %s %#v", code, result.ProbeResult)
		}
	}
	if peer.Commands.Load() != before || peer.Auth.Load() != auth {
		t.Fatal("rejected command contacted the SSH peer")
	}
}
