package ipc

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"infradesktop/internal/adapters/synthetic"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

const slowRequestWork = 4 * time.Second * foundation.RaceScale

func TestCredentialLoginOutlivesOrdinaryRequestBudget(t *testing.T) {
	root := mustShortTempDir(t, "id-cred-")
	dirs := makeAccountIntegrationDirs(t, root)
	state := openInspectStateFromTemplate(t, dirs["state"])
	uid := uint32(os.Getuid())
	store := &slowFirstAccessUpdate{Store: state, delay: slowRequestWork}
	service := access.New(store, testCrypto, time.Now, uid, "fixture", state)
	server, err := ListenAccess(dirs["runtime"], uid, service, foundation.Status{Instance: "credential"}, state.Close)
	if err != nil {
		state.Close()
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
	})
	client := NewAccountClient(dirs["runtime"], dirs["client"], uid)
	started := time.Now()
	result := client.Call(ctx, Request{Op: "access.login", Name: "tech", Password: "isolated-inspect-password"})
	elapsed := time.Since(started)
	if result.Code != foundation.OK || result.Data == nil || !result.Data.Authenticated || elapsed < slowRequestWork {
		t.Fatalf("login after a slow durable update: code=%s elapsed=%s", result.Code, elapsed)
	}
}

type slowFirstAccessUpdate struct {
	access.Store
	delay time.Duration
}

func (s *slowFirstAccessUpdate) Update(ctx context.Context, update func(*access.State) access.Code) access.Code {
	if s.delay > 0 {
		delay := s.delay
		s.delay = 0
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return access.Unavailable
		case <-timer.C:
		}
	}
	return s.Store.Update(ctx, update)
}

type slowRequestSource struct {
	finished chan foundation.Code
}

func (s slowRequestSource) Read(ctx context.Context, _ string) (int, foundation.Code) {
	timer := time.NewTimer(slowRequestWork)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		s.finished <- foundation.Deadline
		return 0, foundation.Deadline
	case <-timer.C:
		s.finished <- foundation.OK
		return 1, foundation.OK
	}
}

func TestOrdinaryRequestRetainsReadBudget(t *testing.T) {
	source := slowRequestSource{finished: make(chan foundation.Code, 1)}
	rig := start(t, source, time.Now, "", "read-budget")
	client := NewClient(rig.dir, uint32(os.Getuid()))
	started := time.Now()
	result := client.Call(context.Background(), "foundation.observe", "fixture")
	elapsed := time.Since(started)
	if result.Code != foundation.Deadline || elapsed < Budget-100*time.Millisecond || elapsed >= slowRequestWork {
		t.Fatalf("ordinary request: code=%s elapsed=%s", result.Code, elapsed)
	}
	select {
	case code := <-source.finished:
		if code != foundation.Deadline {
			t.Fatal("server allowed ordinary read to finish past its budget")
		}
	case <-time.After(time.Second):
		t.Fatal("server did not cancel the ordinary read")
	}
}

func TestSilentConnectionClosesWithinReadBudget(t *testing.T) {
	rig := start(t, synthetic.Source{}, time.Now, "", "idle-budget")
	started := time.Now()
	conn := dial(t, rig)
	if err := conn.SetReadDeadline(started.Add(slowRequestWork)); err != nil {
		t.Fatal(err)
	}
	var byteRead [1]byte
	_, err := conn.Read(byteRead[:])
	elapsed := time.Since(started)
	if !errors.Is(err, io.EOF) || elapsed < Budget-100*time.Millisecond || elapsed >= slowRequestWork {
		t.Fatalf("silent connection: error=%v elapsed=%s", err, elapsed)
	}
}
