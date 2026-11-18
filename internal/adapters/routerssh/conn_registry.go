package routerssh

import (
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
)

// Registry keeps at most one persistent SSH connection per equipment ID.
type Registry struct {
	mu      sync.Mutex
	entries map[string]*deviceConnEntry
	closed  atomic.Bool
}

type deviceConnEntry struct {
	dialSem    chan struct{}
	mu         sync.Mutex
	conn       *managedConn
	everOpened bool
}

type connDialSpec struct {
	device equipment.Device
	user   string
	secret string
	check  func() equipment.Code
	budget time.Duration
}

func NewRegistry() *Registry {
	return &Registry{entries: map[string]*deviceConnEntry{}}
}

func (r *Registry) Close() {
	r.mu.Lock()
	r.closed.Store(true)
	entries := make([]*deviceConnEntry, 0, len(r.entries))
	for _, e := range r.entries {
		entries = append(entries, e)
	}
	r.entries = map[string]*deviceConnEntry{}
	r.mu.Unlock()
	for _, e := range entries {
		e.mu.Lock()
		mc := e.conn
		e.conn = nil
		e.mu.Unlock()
		if mc != nil {
			mc.close("registry_close")
		}
	}
}

func (r *Registry) closeConn(deviceID string, target *managedConn, reason string) {
	if r == nil || target == nil {
		return
	}
	r.mu.Lock()
	e := r.entries[deviceID]
	r.mu.Unlock()
	if e != nil {
		e.mu.Lock()
		if e.conn == target {
			e.conn = nil
		}
		e.mu.Unlock()
	}
	target.close(reason)
}

func (r *Registry) entryFor(deviceID string) *deviceConnEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed.Load() {
		return nil
	}
	e := r.entries[deviceID]
	if e == nil {
		e = &deviceConnEntry{dialSem: make(chan struct{}, 1)}
		r.entries[deviceID] = e
	}
	return e
}

func registryDeviceKey(d equipment.Device) string {
	if d.ID != "" {
		return d.ID
	}
	return net.JoinHostPort(d.Address, strconv.Itoa(d.Port))
}

func authDigest(d equipment.Device, user, secret string) [32]byte {
	h := sha256.New()
	for _, part := range []string{d.Address, strconv.Itoa(d.Port), d.Fingerprint, user, secret} {
		// ignored: sha256.Hash.Write never returns an error.
		_, _ = h.Write([]byte(part))
		// ignored: sha256.Hash.Write never returns an error.
		_, _ = h.Write([]byte{0})
	}
	var out [32]byte
	h.Sum(out[:0])
	return out
}

func (r *Registry) acquire(
	ctx context.Context,
	d equipment.Device,
	user, secret string,
	check func() equipment.Code,
	budget time.Duration,
) (*managedConn, bool, equipment.Code) {
	defer func() { secret = "" }()
	if check != nil {
		if c := check(); c != equipment.OK {
			return nil, false, c
		}
	}
	e := r.entryFor(registryDeviceKey(d))
	if e == nil {
		return nil, false, equipment.RadioCodeSSHConnectionLost
	}
	want := authDigest(d, user, secret)
	if mc := e.matchingConn(want); mc != nil {
		return mc, true, equipment.OK
	}
	spec := connDialSpec{device: d, user: user, secret: secret, check: check, budget: budget}
	secret = ""
	return r.dialEntry(ctx, e, want, spec)
}

func (e *deviceConnEntry) matchingConn(want [32]byte) *managedConn {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.conn != nil && !e.conn.isClosed() && e.conn.digest == want {
		return e.conn
	}
	return nil
}

func (r *Registry) dialEntry(
	ctx context.Context,
	e *deviceConnEntry,
	want [32]byte,
	spec connDialSpec,
) (*managedConn, bool, equipment.Code) {
	defer func() { spec.secret = "" }()
	select {
	case e.dialSem <- struct{}{}:
	case <-ctx.Done():
		return nil, false, contextErrorCode(ctx)
	}
	defer func() { <-e.dialSem }()

	if mc := e.matchingConn(want); mc != nil {
		return mc, true, equipment.OK
	}
	reason := e.prepareReopenReason()
	if spec.check != nil {
		if c := spec.check(); c != equipment.OK {
			return nil, false, c
		}
	}
	deviceID := registryDeviceKey(spec.device)
	mc, code := dialManagedConn(ctx, deviceID, want, spec)
	spec.secret = ""
	if code != equipment.OK {
		logConnDialFailure(deviceID, code)
		return nil, false, code
	}
	e.mu.Lock()
	if r.closed.Load() {
		e.mu.Unlock()
		mc.close("registry_close")
		return nil, false, equipment.RadioCodeSSHConnectionLost
	}
	e.conn = mc
	e.everOpened = true
	e.mu.Unlock()
	if reason == "" {
		log.Printf("routerssh conn event=open device=%s reason=initial", deviceID)
	} else {
		log.Printf("routerssh conn event=reopen device=%s reason=%s", deviceID, reason)
	}
	return mc, false, equipment.OK
}

func (e *deviceConnEntry) prepareReopenReason() string {
	e.mu.Lock()
	old := e.conn
	ever := e.everOpened
	if old != nil {
		e.conn = nil
	}
	e.mu.Unlock()
	if old != nil {
		if old.isClosed() {
			return "lost"
		}
		old.close("config_changed")
		return "config_changed"
	}
	if ever {
		return "lost"
	}
	return ""
}

func (r *Registry) reopen(
	ctx context.Context,
	d equipment.Device,
	failed *managedConn,
	user, secret string,
	check func() equipment.Code,
) (*managedConn, equipment.Code) {
	defer func() { secret = "" }()
	r.closeConn(registryDeviceKey(d), failed, "lost")
	// ignored: reopen discards the reused flag because failed was just closed.
	mc, _, code := r.acquire(ctx, d, user, secret, check, equipment.QueryBudget)
	secret = ""
	return mc, code
}

func dialManagedConn(
	ctx context.Context,
	deviceID string,
	want [32]byte,
	spec connDialSpec,
) (*managedConn, equipment.Code) {
	defer func() { spec.secret = "" }()
	budget := spec.budget
	if budget <= 0 || budget > 15*time.Second {
		budget = 15 * time.Second
	}
	dialCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	endpoint := net.JoinHostPort(spec.device.Address, strconv.Itoa(spec.device.Port))
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(dialCtx, "tcp", endpoint)
	if err != nil {
		if timedOut(dialCtx, err) {
			return nil, equipment.RadioCodeDeadlineExceeded
		}
		return nil, equipment.RadioCodeConnectFailed
	}
	stop := context.AfterFunc(dialCtx, func() {
		// ignored: cancel closes the socket to abort handshake.
		_ = conn.Close()
	})
	defer stop()
	if deadline, ok := dialCtx.Deadline(); ok {
		// ignored: handshake timeout bounds socket read/write.
		_ = conn.SetDeadline(deadline)
	}
	client, code := handshakeManagedConn(dialCtx, conn, spec)
	spec.secret = ""
	if code != equipment.OK {
		// ignored: cleanup closes failed handshake socket.
		_ = conn.Close()
		return nil, code
	}
	if !stop() || dialCtx.Err() != nil {
		// ignored: cleanup closes cancelled SSH client.
		_ = client.Close()
		return nil, contextErrorCode(dialCtx)
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		// ignored: cleanup closes client after deadline reset failure.
		_ = client.Close()
		return nil, equipment.RadioCodeSSHConnectionLost
	}
	return newManagedConn(deviceID, want, client, conn), equipment.OK
}

func handshakeManagedConn(
	ctx context.Context,
	conn net.Conn,
	spec connDialSpec,
) (*ssh.Client, equipment.Code) {
	defer func() { spec.secret = "" }()
	d, user, secret, check := spec.device, spec.user, spec.secret, spec.check
	cfg := config(user)
	mismatch, hostSeen := false, false
	cfg.HostKeyCallback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
		hostSeen = true
		if d.Fingerprint == "" || ssh.FingerprintSHA256(key) != d.Fingerprint {
			mismatch = true
			return errors.New("host key mismatch")
		}
		if check != nil {
			if c := check(); c != equipment.OK {
				return errors.New("authorization changed")
			}
		}
		return nil
	}
	cfg.Auth = []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
		if check != nil {
			if c := check(); c != equipment.OK {
				return "", errors.New("authorization changed")
			}
		}
		return secret, nil
	})}
	cc, ch, req, err := ssh.NewClientConn(conn, net.JoinHostPort(d.Address, strconv.Itoa(d.Port)), cfg)
	secret = ""
	cfg.Auth = nil
	if err != nil {
		return nil, ppHandshakeFailure(ctx, err, mismatch, hostSeen)
	}
	return ssh.NewClient(cc, ch, req), equipment.OK
}
