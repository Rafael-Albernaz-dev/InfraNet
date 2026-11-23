package ipc

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"infradesktop/internal/modules/foundation"
)

func makeAccountIntegrationDirs(t *testing.T, root string) map[string]string {
	t.Helper()
	dirs := map[string]string{}
	for _, n := range []string{"runtime", "state", "client", "other", "password"} {
		dirs[n] = filepath.Join(root, n)
		if e := os.Mkdir(dirs[n], 0700); e != nil {
			t.Fatal(e)
		}
	}
	return dirs
}

func runAccountIntegrationHoldChild(t *testing.T, ctx context.Context, cmd *exec.Cmd, c2 *AccountClient) {
	t.Helper()
	cmd.Env = append(cmd.Env, "INFRADESKTOP_TEST_HOLD=1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	wait := startOwnedChild(t, cmd)
	file := pipe.(*os.File)
	if err := file.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(file).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("child readiness: %q %v", line, err)
	}
	assertSession := func() {
		t.Helper()
		r := c2.exchange(ctx, Request{
			Op: "access.snapshot", Session: c2.session, Profile: c2.profile, Activation: c2.activation,
		})
		if r.Code != foundation.OK || r.Data == nil || !r.Data.Authenticated {
			t.Fatalf("live parent session lost: %s", r.Code)
		}
	}
	assertSession()
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = wait()
	assertSession()
}

func exerciseOwnerChildGrants(t *testing.T, ctx context.Context, root string, c2 *AccountClient) {
	t.Helper()
	// Independent OS processes exercise abandoned leases, including SIGKILL.
	for i := 0; i < 64; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestIntegrationOwnerChild$")
		cmd.Env = append(os.Environ(), "INFRADESKTOP_TEST_CHILD="+root,
			"INFRADESKTOP_STOLEN_SESSION="+c2.session,
			"INFRADESKTOP_STOLEN_PROFILE="+c2.profile,
			"INFRADESKTOP_STOLEN_ACTIVATION="+c2.activation)
		if i < 2 {
			runAccountIntegrationHoldChild(t, ctx, cmd, c2)
		} else if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("process reopen %d: %v %s", i+1, err, out)
		}
	}
	alive := c2.exchange(ctx, Request{
		Op: "access.snapshot", Session: c2.session, Profile: c2.profile, Activation: c2.activation,
	})
	if alive.Code != foundation.OK || !alive.Data.Authenticated {
		t.Fatalf("parent after 64 children: %s", alive.Code)
	}
}

func assertAccountBoundaryAndLogout(
	t *testing.T, dirs map[string]string, c, c2 *AccountClient, oldGrant string,
) {
	t.Helper()
	ctx, id := context.Background(), c2.profile
	other := NewAccountClient(dirs["runtime"], dirs["other"], uint32(os.Getuid()))
	if r := other.Call(ctx, Request{Op: "access.bootstrap"}); r.Code != foundation.OK || r.Data.Authenticated {
		t.Fatal("cross client grant leaked")
	}
	r := c.transport.exchange(ctx, Request{
		Version: 1, ContractRevision: ProductRevision, RequestID: "deny", Op: "access.snapshot",
		Capability: "wrong", Session: c.session, Profile: c.profile, Activation: c.activation,
	})
	if r.Code != foundation.Unauthenticated {
		t.Fatal("capability bypass")
	}
	r = c.transport.exchange(ctx, Request{
		Version: 1, RequestID: "deny", Op: "foundation.status",
		Session: c.session, Profile: c.profile, Activation: c.activation,
	})
	if r.Code != foundation.Invalid {
		t.Fatal("synthetic route exposed")
	}
	oldActivation := c.activation
	if sel := c2.Call(ctx, Request{Op: "company.select", Name: id}); sel.Code != foundation.OK {
		t.Fatal(sel.Code)
	}
	cap, _ := readCapability(dirs["runtime"], uint32(os.Getuid()))
	r = c.transport.exchange(ctx, Request{
		Version: 1, ContractRevision: ProductRevision, RequestID: "old", Op: "access.snapshot",
		Capability: cap, Session: c.session, Profile: id, Activation: oldActivation,
	})
	if r.Code != foundation.ProfileChanged {
		t.Fatal("late old activation accepted")
	}
	if lo := c2.Call(ctx, Request{Op: "access.logout"}); lo.Code != foundation.OK {
		t.Fatal(lo.Code)
	}
	if r := c.exchange(ctx, Request{Op: "access.resume", Grant: oldGrant}); r.Code != foundation.Unauthenticated {
		t.Fatal("revoked grant resumed")
	}
	r = c.exchange(ctx, Request{
		Op: "access.snapshot", Session: c.session, Profile: c.profile, Activation: c.activation,
	})
	if r.Code != foundation.Unauthenticated {
		t.Fatal("revoked session accepted")
	}
	r = NewAccountClient(dirs["runtime"], dirs["client"], uint32(os.Getuid())).Call(ctx, Request{Op: "access.bootstrap"})
	if r.Code != foundation.OK || r.Data.Authenticated {
		t.Fatal("logout resurrected")
	}
}
