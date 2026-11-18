package routerssh_test

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func TestRegistryQueuesFifthConcurrentRead(t *testing.T) {
	started, release := make(chan struct{}, 5), make(chan struct{})
	srv := startFakeSSHServer(t, "secret-1", false, func(cmd string) (string, bool) {
		if cmd == deviceparse.IdentityCommand {
			started <- struct{}{}
			<-release
		}
		return registryCommandHandler(cmd)
	})
	reg := routerssh.NewRegistry()
	defer reg.Close()
	defer close(release)
	d := equipment.Device{ID: "dev-cap", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	results := make(chan equipment.Code, 5)
	adapter := routerssh.Adapter{Registry: reg}
	for range 5 {
		go func() {
			_, code := adapter.Query(ctx, d, "reader", "secret-1", func() equipment.Code { return equipment.OK })
			results <- code
		}()
	}
	for range 4 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("four reads did not enter the shared connection")
		}
	}
	select {
	case <-started:
		t.Fatalf("fifth read opened a channel while %d channels were active", srv.active.Load())
	case <-time.After(150 * time.Millisecond):
	}
	if active := srv.active.Load(); active != 4 {
		t.Fatalf("active channels = %d, want 4", active)
	}
	release <- struct{}{}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("fifth read did not resume after a channel was released")
	}
	for range 4 {
		release <- struct{}{}
	}
	for range 5 {
		if code := <-results; code != equipment.OK {
			t.Fatalf("read finished with %s", code)
		}
	}
	if srv.conns.Load() != 1 {
		t.Fatalf("opened %d SSH connections, want 1", srv.conns.Load())
	}
}
