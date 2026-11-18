package routerssh

import (
	"context"
	"crypto/sha256"
	"errors"
	"log"
	"net"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
)

type FirstSampleSnapshot struct {
	Scope     string `json:"scope,omitempty"`
	Source    string `json:"source,omitempty"`
	ElapsedMS int64  `json:"elapsed_ms"`
	At        string `json:"at,omitempty"`
}

type ConnSnapshot struct {
	FirstSample    *FirstSampleSnapshot `json:"first_sample,omitempty"`
	DeviceID       string               `json:"device_id"`
	OpenedAt       string               `json:"opened_at,omitempty"`
	ActiveChannels int                  `json:"active_channels"`
	Reopens        int                  `json:"reopens"`
	ReopenReason   string               `json:"reopen_reason,omitempty"`
	LastError      equipment.Code       `json:"last_error,omitempty"`
	LastErrorAt    string               `json:"last_error_at,omitempty"`
	Open           bool                 `json:"open"`
	Serialized     bool                 `json:"serialized,omitempty"`
}

// Registry keeps at most one persistent SSH connection per equipment ID.
type Registry struct {
	mu      sync.Mutex
	entries map[string]*deviceConnEntry
	closed  atomic.Bool
}

type deviceConnEntry struct {
	dialSem      chan struct{}
	mu           sync.Mutex
	conn         *managedConn
	everOpened   bool
	openedAt     time.Time
	reopens      int
	reopenReason string
	lastError    equipment.Code
	lastErrorAt  time.Time
	firstSample  *FirstSampleSnapshot
	liveCounters *liveCounterSnapshot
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
			e.liveCounters = nil
			if reason != "" && reason != "registry_close" {
				e.reopenReason = reason
			}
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
		e.recordDialFailure(code)
		logConnDialFailure(deviceID, code)
		return nil, false, code
	}
	if !r.recordOpened(e, mc, reason) {
		mc.close("registry_close")
		return nil, false, equipment.RadioCodeSSHConnectionLost
	}
	if reason == "" {
		log.Printf("routerssh conn event=open device=%s reason=initial", deviceID)
	} else {
		log.Printf("routerssh conn event=reopen device=%s reason=%s", deviceID, reason)
	}
	return mc, false, equipment.OK
}

func (e *deviceConnEntry) recordDialFailure(code equipment.Code) {
	e.mu.Lock()
	e.lastError = code
	e.lastErrorAt = time.Now().UTC()
	e.mu.Unlock()
}

func (r *Registry) recordOpened(e *deviceConnEntry, mc *managedConn, reason string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r.closed.Load() {
		return false
	}
	e.conn = mc
	e.everOpened = true
	e.openedAt = time.Now().UTC()
	e.lastError = ""
	e.lastErrorAt = time.Time{}
	if reason != "" {
		e.reopens++
		e.reopenReason = reason
	}
	return true
}

func (e *deviceConnEntry) prepareReopenReason() string {
	e.mu.Lock()
	old := e.conn
	ever := e.everOpened
	if old != nil {
		e.conn = nil
		e.liveCounters = nil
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

func (r *Registry) RecordFirstSample(deviceID, scope, source string, elapsedMS int64, at time.Time) {
	if r == nil || deviceID == "" {
		return
	}
	e := r.entryFor(deviceID)
	if e == nil {
		return
	}
	stamp := ""
	if !at.IsZero() {
		stamp = equipment.PPTime(at)
	}
	e.mu.Lock()
	e.firstSample = &FirstSampleSnapshot{Scope: scope, Source: source, ElapsedMS: elapsedMS, At: stamp}
	e.mu.Unlock()
}

func (r *Registry) Snapshots() []ConnSnapshot {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	keys := make([]string, 0, len(r.entries))
	entries := make(map[string]*deviceConnEntry, len(r.entries))
	for k, e := range r.entries {
		keys = append(keys, k)
		entries[k] = e
	}
	r.mu.Unlock()
	sort.Strings(keys)
	out := make([]ConnSnapshot, 0, len(keys))
	for _, k := range keys {
		out = append(out, snapshotEntry(k, entries[k]))
	}
	return out
}

func snapshotEntry(deviceID string, e *deviceConnEntry) ConnSnapshot {
	e.mu.Lock()
	mc := e.conn
	opened := e.openedAt
	reopens := e.reopens
	reason := e.reopenReason
	lastErr := e.lastError
	lastErrAt := e.lastErrorAt
	var sample *FirstSampleSnapshot
	if e.firstSample != nil {
		cp := *e.firstSample
		sample = &cp
	}
	e.mu.Unlock()
	snap := ConnSnapshot{
		DeviceID:     deviceID,
		Reopens:      reopens,
		ReopenReason: reason,
		LastError:    lastErr,
		FirstSample:  sample,
	}
	if !lastErrAt.IsZero() {
		snap.LastErrorAt = equipment.PPTime(lastErrAt)
	}
	if mc != nil {
		mc.mu.Lock()
		open, active, ser := !mc.closed, mc.active, mc.serialized
		mc.mu.Unlock()
		if open {
			snap.Open = true
			snap.ActiveChannels = active
			snap.Serialized = ser
			if !opened.IsZero() {
				snap.OpenedAt = equipment.PPTime(opened)
			}
		}
	}
	return snap
}
