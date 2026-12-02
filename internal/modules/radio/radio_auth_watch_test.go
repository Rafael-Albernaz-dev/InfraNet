package radio

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/access"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type signalingCountingAuth struct {
	mu      sync.Mutex
	sig     chan struct{}
	revoked atomic.Bool
	calls   atomic.Int64
}

func newSignalingCountingAuth() *signalingCountingAuth {
	return &signalingCountingAuth{sig: make(chan struct{})}
}

func (a *signalingCountingAuth) WithAuthorization(_ context.Context, _ uint32, _ access.Command, f func(uint64) Code) Code {
	a.calls.Add(1)
	if a.revoked.Load() {
		return access.Unauthorized
	}
	return f(1)
}

func (a *signalingCountingAuth) InvalidationSignal() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sig
}

func (a *signalingCountingAuth) Revoke() {
	a.revoked.Store(true)
	a.mu.Lock()
	close(a.sig)
	a.sig = make(chan struct{})
	a.mu.Unlock()
}

func TestRadioLiveZeroAuthQueriesWhenUnchanged(t *testing.T) {
	r := &radioLiveRemote{holdAfter: 1}
	s, q, in, _ := radioHarness(t, r)
	auth := newSignalingCountingAuth()
	s.Auth = auth
	for key, cost := range s.radioCosts {
		cost.Interval = 5
		s.radioCosts[key] = cost
	}
	_, c := s.HandleRadio(context.Background(), q, in)
	if c != OK {
		t.Fatal(c)
	}
	deadline := time.Now().Add(2 * time.Second)
	for r.calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if r.calls.Load() < 2 {
		t.Fatal("radio reading did not complete initial tick")
	}
	time.Sleep(20 * time.Millisecond)
	afterInit := auth.calls.Load()
	time.Sleep(300 * time.Millisecond)
	afterWait := auth.calls.Load()
	if afterWait != afterInit {
		t.Fatalf("expected 0 authorization queries while unchanged, got %d", afterWait-afterInit)
	}
	s.Close()
}

func TestRadioLiveCredentialRevocationCutsWithinOneSecond(t *testing.T) {
	r := &radioLiveRemote{holdAfter: 1}
	s, q, in, _ := radioHarness(t, r)
	auth := newSignalingCountingAuth()
	s.Auth = auth
	for key, cost := range s.radioCosts {
		cost.Interval = 5
		s.radioCosts[key] = cost
	}
	v, c := s.HandleRadio(context.Background(), q, in)
	if c != OK {
		t.Fatal(c)
	}
	deadline := time.Now().Add(time.Second)
	for r.calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if r.calls.Load() < 2 {
		t.Fatal("no completed tick before revocation")
	}
	started := time.Now()
	auth.Revoke()
	done := make(chan struct{})
	go func() { s.WG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("revoked radio reading did not stop within 1s")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("revocation took %v (> 1s)", elapsed)
	}
	s.Mu.Lock()
	got := s.Jobs[v.Job.ID].View.Code
	s.Mu.Unlock()
	if got != access.Unauthorized || r.closes.Load() != 2 {
		t.Fatalf("unexpected state after revocation: code=%s closes=%d", got, r.closes.Load())
	}
}

type realWatchAccessStore struct {
	mu    sync.Mutex
	state access.State
}

func (s *realWatchAccessStore) Read(context.Context) (access.State, access.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, access.OK
}

func (s *realWatchAccessStore) Update(_ context.Context, f func(*access.State) access.Code) access.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	return f(&s.state)
}

type realWatchCrypto struct {
	mu   sync.Mutex
	next int
}

func (c *realWatchCrypto) Hash(p string) (access.Verifier, access.Code) {
	return access.Verifier{Algorithm: "test", Hash: []byte(p)}, access.OK
}

func (c *realWatchCrypto) Verify(p string, v access.Verifier) bool { return string(v.Hash) == p }

func (c *realWatchCrypto) Token() (string, access.Code) {
	c.mu.Lock()
	c.next++
	n := c.next
	c.mu.Unlock()
	return fmt.Sprintf("%064d", n), access.OK
}

func (c *realWatchCrypto) Digest(s string) []byte { return []byte("digest:" + s) }

func (c *realWatchCrypto) Equal(a, b []byte) bool { return string(a) == string(b) }

func newRealRadioAuth(t *testing.T, profile string) (*access.Service, *realWatchAccessStore, access.Command) {
	t.Helper()
	if profile == "" {
		profile = "synthetic"
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC).UnixNano())
	nowFn := func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	store := &realWatchAccessStore{}
	svc := access.New(store, &realWatchCrypto{}, nowFn, 1000, "active")
	if _, c := svc.Handle(context.Background(), 1000, access.Command{
		Op: "access.register", Name: "Admin", Password: "secret-password-1", Owner: "owner-1",
	}); c != access.OK {
		t.Fatalf("access.register failed: %s", c)
	}
	store.mu.Lock()
	store.state.Account.Profile = profile
	store.state.Companies = []access.Company{{ID: profile, Name: profile}}
	store.mu.Unlock()
	v, c := svc.Handle(context.Background(), 1000, access.Command{
		Op: "access.login", Name: "Admin", Password: "secret-password-1", Owner: "owner-1",
	})
	if c != access.OK || v.Session == "" {
		t.Fatalf("access.login failed: %s", c)
	}
	return svc, store, access.Command{
		Session: v.Session, Owner: "owner-1",
		Profile: v.Profile, ExpectedProfile: v.Profile,
		Activation: v.Activation, ExpectedActivation: v.Activation,
	}
}

func TestRadioPersistentCutsOnSilentRevocationAndReap(t *testing.T) {
	for _, cause := range []string{"silent_revocation", "reap"} {
		t.Run(cause, func(t *testing.T) {
			r := &radioLiveRemote{holdAfter: 1}
			s, q, in, _ := radioHarness(t, r)
			auth, store, scope := newRealRadioAuth(t, q.Scope.Profile)
			s.Auth = auth
			q.UID, q.Scope = 1000, scope
			for key, cost := range s.radioCosts {
				cost.Interval = 5
				s.radioCosts[key] = cost
			}
			if _, c := s.HandleRadio(context.Background(), q, in); c != OK {
				t.Fatalf("HandleRadio failed: %s", c)
			}
			deadline := time.Now().Add(time.Second)
			for r.calls.Load() < 2 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if r.calls.Load() < 2 {
				t.Fatal("initial tick did not complete")
			}
			started := time.Now()
			if cause == "silent_revocation" {
				store.mu.Lock()
				acc := *store.state.Account
				acc.Epoch++
				store.state.Account = &acc
				store.mu.Unlock()
			} else {
				auth.Reap(func(string) bool { return false })
			}
			done := make(chan struct{})
			go func() { s.WG.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatalf("persistent radio did not stop on %s within 1s", cause)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("persistent radio stop on %s took %v (> 1s)", cause, elapsed)
			}
			s.Close()
		})
	}
}

type blockingRadioOnceRemote struct {
	*radioLiveRemote
	entered chan struct{}
	release chan struct{}
}

func (r *blockingRadioOnceRemote) ReadRadio(
	ctx context.Context, _ Device, _, _ string, _ RadioFamily, _ func() Code,
) (*RadioReading, Code) {
	close(r.entered)
	select {
	case <-r.release:
		return nil, OK
	case <-ctx.Done():
		return nil, Cancelled
	}
}

func (r *blockingRadioOnceRemote) Inspect(ctx context.Context, _ Device) (string, Code) {
	close(r.entered)
	select {
	case <-r.release:
		return "SHA256:test", OK
	case <-ctx.Done():
		return "", Cancelled
	}
}

func TestRadioOnceCutsOnSilentRevocationAndReap(t *testing.T) {
	for _, cause := range []string{"silent_revocation", "reap"} {
		t.Run(cause, func(t *testing.T) {
			baseRemote := &radioLiveRemote{}
			s, q, _, base := radioHarness(t, baseRemote)
			auth, store, scope := newRealRadioAuth(t, q.Scope.Profile)
			s.Auth = auth
			q.UID, q.Scope = 1000, scope
			d := base.devices[base.link.CPE]
			d.CredentialID = radioLiveUUID()
			s.Store = &avulsoStore{radioLiveStore: base, state: State{Devices: []Device{d}}}
			br := &blockingRadioOnceRemote{
				radioLiveRemote: baseRemote,
				entered:         make(chan struct{}),
				release:         make(chan struct{}),
			}
			t.Cleanup(func() { close(br.release); s.Close() })
			s.Remote = br
			in := RadioInput{
				DeviceID: d.ID, Revision: d.Revision, Operation: radioLiveUUID(),
				Mode: RadioOnce, Family: RadioAirOSV6,
			}
			if _, c := s.HandleRadio(context.Background(), q, in); c != OK {
				t.Fatalf("HandleRadio once failed: %s", c)
			}
			<-br.entered
			started := time.Now()
			if cause == "silent_revocation" {
				store.mu.Lock()
				acc := *store.state.Account
				acc.Epoch++
				store.state.Account = &acc
				store.mu.Unlock()
			} else {
				auth.Reap(func(string) bool { return false })
			}
			done := make(chan struct{})
			go func() { s.WG.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatalf("radio once did not stop on %s within 1s", cause)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("radio once stop on %s took %v (> 1s)", cause, elapsed)
			}
		})
	}
}

func TestRadioTOFUCutsOnSilentRevocationAndReap(t *testing.T) {
	for _, cause := range []string{"silent_revocation", "reap"} {
		t.Run(cause, func(t *testing.T) {
			baseRemote := &radioLiveRemote{}
			s, q, _, base := radioHarness(t, baseRemote)
			auth, store, scope := newRealRadioAuth(t, q.Scope.Profile)
			s.Auth = auth
			q.UID, q.Scope = 1000, scope
			d := base.devices[base.link.AP]
			d.Role, d.Fingerprint, d.CredentialID = RolePTP, "", radioLiveUUID()
			s.Store = &avulsoStore{radioLiveStore: base, state: State{Devices: []Device{d}}}
			br := &blockingRadioOnceRemote{
				radioLiveRemote: baseRemote,
				entered:         make(chan struct{}),
				release:         make(chan struct{}),
			}
			t.Cleanup(func() { close(br.release); s.Close() })
			s.Remote = br
			done := make(chan Code, 1)
			go func() {
				_, code := s.pinRadioTOFU(context.Background(), q, d)
				done <- code
			}()
			<-br.entered
			started := time.Now()
			if cause == "silent_revocation" {
				store.mu.Lock()
				acc := *store.state.Account
				acc.Epoch++
				store.state.Account = &acc
				store.mu.Unlock()
			} else {
				auth.Reap(func(string) bool { return false })
			}
			select {
			case code := <-done:
				if code != access.Unauthorized {
					t.Fatalf("expected Unauthorized after %s, got %s", cause, code)
				}
			case <-time.After(time.Second):
				t.Fatalf("radio TOFU did not stop on %s within 1s", cause)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("radio TOFU stop on %s took %v (> 1s)", cause, elapsed)
			}
		})
	}
}

func TestRadioWatchInvalidationDoesNotMissSignalDuringCheck(t *testing.T) {
	s, _, _, _ := radioHarness(t, &radioLiveRemote{})
	auth := newSignalingCountingAuth()
	s.Auth = auth
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	exited := make(chan struct{})
	inCheck := make(chan struct{})
	resumeCheck := make(chan struct{})
	var checks atomic.Int32
	go func() {
		defer close(exited)
		s.watchInvalidation(ctx, done, func() bool {
			if checks.Add(1) == 1 {
				close(inCheck)
				<-resumeCheck
				return true
			}
			return !auth.revoked.Load()
		})
	}()
	time.Sleep(20 * time.Millisecond)
	auth.mu.Lock()
	close(auth.sig)
	auth.sig = make(chan struct{})
	auth.mu.Unlock()
	select {
	case <-inCheck:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("watcher did not enter check")
	}
	auth.Revoke()
	close(resumeCheck)
	select {
	case <-exited:
	case <-time.After(300 * time.Millisecond):
		close(done)
		t.Fatal("watchInvalidation missed signal that arrived during check")
	}
}
