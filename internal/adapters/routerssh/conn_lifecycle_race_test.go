package routerssh_test

import (
	"context"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
)

func TestCancelOneReadKeepsSharedConnectionOpenForSibling(t *testing.T) {
	logs := captureLogs(t)
	var slowStarted, siblingStarted atomic.Bool
	slowHold, siblingHold := make(chan struct{}), make(chan struct{})
	defer close(slowHold)
	closedSibling := false
	defer func() {
		if !closedSibling {
			close(siblingHold)
		}
	}()
	srv := startFakeSSHServer(t, "secret-1", false, func(cmd string) (string, bool) {
		switch cmd {
		case pppoeparse.PPPoECommand:
			slowStarted.Store(true)
			<-slowHold
			return "H\t1\t0\t7.26\t1d2h\nZ\t0\tcomplete\t1d2h\n", true
		case pppoeparse.PPPCatalogCommand:
			siblingStarted.Store(true)
			<-siblingHold
			return "P\t1\nZ\t0\tfalse\n", true
		default:
			return registryCommandHandler(cmd)
		}
	})
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-cancel", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }
	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	ctx1, cancel1 := context.WithCancel(context.Background())
	res1, res2 := launchSiblingReads(ctx1, adapter, d, okCheck)
	waitFlags(t, &slowStarted, &siblingStarted)
	cancel1()
	if c1 := <-res1; c1 != equipment.Cancelled {
		t.Fatalf("cancelled read returned %s, want CANCELLED", c1)
	}
	time.Sleep(250 * time.Millisecond)
	close(siblingHold)
	closedSibling = true
	if c2 := <-res2; c2 != equipment.OK {
		t.Fatalf("sibling read failed after peer cancel: %s", c2)
	}
	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK || srv.conns.Load() != 1 {
		t.Fatalf("connection did not stay open: code=%s conns=%d", c, srv.conns.Load())
	}
	if out := logs.String(); strings.Contains(out, "event=reopen") || strings.Contains(out, "event=close") {
		t.Fatalf("unexpected connection teardown/reopen on cancel: %s", out)
	}
}

func launchSiblingReads(
	ctx1 context.Context, adapter routerssh.Adapter, d equipment.Device, okCheck func() equipment.Code,
) (chan equipment.Code, chan equipment.Code) {
	res1, res2 := make(chan equipment.Code, 1), make(chan equipment.Code, 1)
	go func() {
		_, c := adapter.CollectPPPoE(ctx1, d, "reader", "secret-1", okCheck)
		res1 <- c
	}()
	go func() {
		req := equipment.PPReadRequest{
			Device: d, User: "reader", Secret: "secret-1", Scope: equipment.PPPCatalogScope, Check: okCheck,
		}
		_, c := adapter.ReadPP(context.Background(), req)
		res2 <- c
	}()
	return res1, res2
}

func waitFlags(t *testing.T, a, b *atomic.Bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for (!a.Load() || !b.Load()) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !a.Load() || !b.Load() {
		t.Fatal("both readings did not start on shared connection")
	}
}

func TestCancelReadClosesDeadTransportWhenKeepaliveFails(t *testing.T) {
	logs := captureLogs(t)
	inFlight, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	srv := startFakeSSHServer(t, "secret-1", false, func(cmd string) (string, bool) {
		if cmd == deviceparse.IdentityCommand {
			close(inFlight)
			<-release
		}
		return registryCommandHandler(cmd)
	})
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-dead", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }

	ctx, cancel := context.WithCancel(context.Background())
	res := make(chan equipment.Code, 1)
	go func() {
		_, c := adapter.Query(ctx, d, "reader", "secret-1", okCheck)
		res <- c
	}()
	select {
	case <-inFlight:
	case <-time.After(2 * time.Second):
		t.Fatal("query did not reach server")
	}
	// Drop server TCP socket abruptly so keepalive/transport cannot respond, then cancel.
	srv.dropCurrent()
	cancel()
	if c := <-res; c != equipment.Cancelled && c != equipment.RadioCodeSSHConnectionLost {
		t.Fatalf("unexpected code on dead transport cancel: %s", c)
	}
	deadline := time.Now().Add(time.Second)
	for !strings.Contains(logs.String(), "event=close device=dev-dead") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(logs.String(), "event=close device=dev-dead") {
		t.Fatalf("expected close event for dead transport: %s", logs.String())
	}
	_ = net.ErrClosed
}

func TestRegistryCloseConcurrentWithAcquire(t *testing.T) {
	srv := startFakeSSHServer(t, "secret-1", false, registryCommandHandler)
	d := equipment.Device{ID: "dev-race", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	okCheck := func() equipment.Code { return equipment.OK }
	for iter := 0; iter < 15; iter++ {
		reg := routerssh.NewRegistry()
		adapter := routerssh.Adapter{Registry: reg}
		var wg sync.WaitGroup
		for g := 0; g < 4; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _ = adapter.Query(context.Background(), d, "reader", "secret-1", okCheck)
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg.Close()
		}()
		wg.Wait()
	}
}
