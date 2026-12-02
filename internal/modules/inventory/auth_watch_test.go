package inventory_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

type watchAccessStore struct {
	mu    sync.Mutex
	state access.State
}

func (s *watchAccessStore) Read(context.Context) (access.State, access.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, access.OK
}

func (s *watchAccessStore) Update(_ context.Context, f func(*access.State) access.Code) access.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	return f(&s.state)
}

type watchAccessCrypto struct {
	mu   sync.Mutex
	next int
}

func (c *watchAccessCrypto) Hash(p string) (access.Verifier, access.Code) {
	return access.Verifier{Algorithm: "test", Hash: []byte(p)}, access.OK
}

func (c *watchAccessCrypto) Verify(p string, v access.Verifier) bool { return string(v.Hash) == p }

func (c *watchAccessCrypto) Token() (string, access.Code) {
	c.mu.Lock()
	c.next++
	n := c.next
	c.mu.Unlock()
	return fmt.Sprintf("%064d", n), access.OK
}

func (c *watchAccessCrypto) Digest(s string) []byte { return []byte("digest:" + s) }

func (c *watchAccessCrypto) Equal(a, b []byte) bool { return string(a) == string(b) }

func newRealWatchAuth(t *testing.T) (*access.Service, *watchAccessStore, access.Command) {
	t.Helper()
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC).UnixNano())
	nowFn := func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	store := &watchAccessStore{}
	svc := access.New(store, &watchAccessCrypto{}, nowFn, 1000, "act-1")
	setup := access.Command{
		Op: "access.register", Name: "Admin", Password: "secret-password-1",
		Owner: "owner-1",
	}
	if _, c := svc.Handle(context.Background(), 1000, setup); c != access.OK {
		t.Fatalf("access.register failed: %s", c)
	}
	store.mu.Lock()
	store.state.Account.Profile = "company"
	store.state.Companies = []access.Company{{ID: "company", Name: "Company"}}
	store.mu.Unlock()
	v, c := svc.Handle(context.Background(), 1000, access.Command{
		Op: "access.login", Name: "Admin", Password: "secret-password-1", Owner: "owner-1",
	})
	if c != access.OK || v.Session == "" {
		t.Fatalf("access.login failed: %s", c)
	}
	scope := access.Command{
		Session: v.Session, Owner: "owner-1",
		Profile: v.Profile, ExpectedProfile: v.Profile,
		Activation: v.Activation, ExpectedActivation: v.Activation,
	}
	return svc, store, scope
}

func startBlockedInventoryQuery(
	t *testing.T, auth equipment.Authorizer, scope access.Command,
) (*inventory.Service, runningBlockRemote) {
	t.Helper()
	id, cred := fixtureUUID(), fixtureUUID()
	dev := equipment.Device{
		ID: id, Name: "Router-Test", Address: "192.0.2.10", Port: 22,
		Transport: equipment.TransportSSH, Role: equipment.RoleOther, Revision: 1,
		Active: true, Fingerprint: "SHA256:test", CredentialID: cred,
	}
	store := &runningBlockStore{state: equipment.State{
		Company: scope.Profile, WrappedKey: []byte{1},
		Devices:     []equipment.Device{dev},
		Credentials: []equipment.SealedCredential{{Metadata: equipment.Credential{ID: cred, Revision: 1}}},
	}}
	remote := runningBlockRemote{entered: make(chan struct{}), release: make(chan struct{})}
	svc := inventory.New(auth, store, runningBlockVault{}, remote, renewalIDs{}, time.Now)
	t.Cleanup(func() { close(remote.release); svc.Close() })
	start := equipment.Command{
		Op: "device.query-start", UID: 1000, Scope: scope, ID: id, Revision: 1, Operation: fixtureUUID(),
	}
	if _, c := svc.Handle(context.Background(), start); c != equipment.OK {
		t.Fatalf("query-start failed: %s", c)
	}
	<-remote.entered
	return svc, remote
}

func TestWatchCutsOnSilentRevocationAndReap(t *testing.T) {
	for _, cause := range []string{"silent_revocation", "reap"} {
		t.Run(cause, func(t *testing.T) {
			auth, store, scope := newRealWatchAuth(t)
			svc, _ := startBlockedInventoryQuery(t, auth, scope)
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
			go func() { svc.WG.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatalf("inventory.Watch did not cancel on %s within 1s", cause)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("inventory.Watch cancel on %s took %v (> 1s)", cause, elapsed)
			}
		})
	}
}

type midCheckAuth struct {
	mu          sync.Mutex
	sig         chan struct{}
	revoked     atomic.Bool
	watchChecks atomic.Int32
	inCheck     chan struct{}
	resumeCheck chan struct{}
}

func newMidCheckAuth() *midCheckAuth {
	return &midCheckAuth{
		sig:         make(chan struct{}),
		inCheck:     make(chan struct{}),
		resumeCheck: make(chan struct{}),
	}
}

func (a *midCheckAuth) InvalidationSignal() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sig
}

func (a *midCheckAuth) Pulse() {
	a.mu.Lock()
	close(a.sig)
	a.sig = make(chan struct{})
	a.mu.Unlock()
}

func (a *midCheckAuth) WithAuthorization(_ context.Context, _ uint32, _ access.Command, f func(uint64) equipment.Code) equipment.Code {
	if a.revoked.Load() {
		return access.Unauthorized
	}
	return f(1)
}

func (a *midCheckAuth) RevokeAndSignal() {
	a.revoked.Store(true)
	a.Pulse()
}

type midCheckWatchAuth struct {
	*midCheckAuth
	watchActive atomic.Bool
}

func (a *midCheckWatchAuth) WithAuthorization(
	ctx context.Context, uid uint32, q access.Command, f func(uint64) equipment.Code,
) equipment.Code {
	if a.watchActive.Load() && a.watchChecks.Add(1) == 1 {
		close(a.inCheck)
		<-a.resumeCheck
		return f(1)
	}
	return a.midCheckAuth.WithAuthorization(ctx, uid, q, f)
}

func TestWatchDoesNotMissInvalidationDuringCheck(t *testing.T) {
	auth := &midCheckWatchAuth{midCheckAuth: newMidCheckAuth()}
	scope := access.Command{Profile: "company", ExpectedProfile: "company", Activation: "act", ExpectedActivation: "act"}
	svc, _ := startBlockedInventoryQuery(t, auth, scope)
	time.Sleep(20 * time.Millisecond)
	auth.watchActive.Store(true)
	auth.Pulse()
	select {
	case <-auth.inCheck:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("watcher did not enter check after first signal")
	}
	auth.RevokeAndSignal()
	close(auth.resumeCheck)
	done := make(chan struct{})
	go func() { svc.WG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("watcher missed invalidation that occurred during check")
	}
}
