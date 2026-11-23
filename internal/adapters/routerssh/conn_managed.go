package routerssh

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type managedConn struct {
	deviceID      string
	digest        [32]byte
	client        *ssh.Client
	conn          net.Conn
	serverVersion string
	legacy        []string
	negotiated    []string
	sshInfo       SSHSnapshot

	mu         sync.Mutex
	cond       *sync.Cond
	active     int
	serialized bool
	closed     bool
}

func newManagedConn(deviceID string, want [32]byte, result sshHandshakeResult, conn net.Conn) *managedConn {
	client := result.Client
	mc := &managedConn{
		deviceID:      deviceID,
		digest:        want,
		client:        client,
		conn:          conn,
		serverVersion: string(client.ServerVersion()),
		legacy:        result.legacy,
		negotiated:    result.negotiated,
		sshInfo:       result.inspect,
	}
	mc.cond = sync.NewCond(&mc.mu)
	go func() {
		// ignored: Wait reports connection termination; close handles idempotently.
		_ = client.Wait()
		mc.close("lost")
	}()
	return mc
}

func (m *managedConn) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func (m *managedConn) close(reason string) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.cond.Broadcast()
	m.mu.Unlock()
	log.Printf("routerssh conn event=close device=%s reason=%s", m.deviceID, reason)
	// ignored: shutdown closes the underlying SSH transport.
	_ = m.client.Close()
}

const (
	keepaliveProbeTimeout = 2 * time.Second
	maxManagedChannels    = 4
)

type sessionOpenResult struct {
	session *ssh.Session
	err     error
}

func (m *managedConn) probeTransport(timeout time.Duration) bool {
	if m.isClosed() {
		return false
	}
	// RouterOS (v6 and v7, measured 17/11) closes the whole connection when it
	// receives keepalive@openssh.com, so that request must never be sent.
	// Liveness is proven by a channel-open round trip, which every read already
	// uses: accepted or rejected, any answer means the transport is alive.
	ch := make(chan bool, 1)
	go func() {
		channel, requests, err := m.client.OpenChannel("session", nil)
		if err == nil {
			go ssh.DiscardRequests(requests)
			// ignored: the probe channel only proves the transport answered.
			_ = channel.Close()
			ch <- true
			return
		}
		var rejected *ssh.OpenChannelError
		ch <- errors.As(err, &rejected)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case alive := <-ch:
		return alive
	case <-timer.C:
		return false
	}
}

func (m *managedConn) releaseSlot() {
	m.mu.Lock()
	m.active--
	m.cond.Broadcast()
	m.mu.Unlock()
}

func (m *managedConn) openSession(ctx context.Context) (*ssh.Session, func(), equipment.Code) {
	stop := context.AfterFunc(ctx, func() {
		m.mu.Lock()
		m.cond.Broadcast()
		m.mu.Unlock()
	})
	defer stop()

	for {
		if code := m.waitChannelSlot(ctx); code != equipment.OK {
			return nil, nil, code
		}
		ch := make(chan sessionOpenResult, 1)
		go func() {
			s, err := m.client.NewSession()
			ch <- sessionOpenResult{session: s, err: err}
		}()
		select {
		case res := <-ch:
			if ctx.Err() != nil {
				m.discardSessionOpen(res)
				return nil, nil, contextErrorCode(ctx)
			}
			if res.err == nil {
				return res.session, m.releaseFunc(res.session), equipment.OK
			}
			if code, retry := m.handleSessionOpenError(res.err); !retry {
				return nil, nil, code
			}
		case <-ctx.Done():
			go func() { m.discardSessionOpen(<-ch) }()
			if !m.probeTransport(keepaliveProbeTimeout) {
				m.close("keepalive_timeout")
			}
			return nil, nil, contextErrorCode(ctx)
		}
	}
}

func (m *managedConn) discardSessionOpen(res sessionOpenResult) {
	if res.err == nil {
		m.releaseFunc(res.session)()
		return
	}
	m.releaseSlot()
}

func (m *managedConn) waitChannelSlot(ctx context.Context) equipment.Code {
	m.mu.Lock()
	defer m.mu.Unlock()
	for (m.active >= maxManagedChannels || m.serialized && m.active > 0) && !m.closed && ctx.Err() == nil {
		m.cond.Wait()
	}
	if m.closed {
		return equipment.RadioCodeSSHConnectionLost
	}
	if ctx.Err() != nil {
		return contextErrorCode(ctx)
	}
	m.active++
	return equipment.OK
}

func (m *managedConn) releaseFunc(session *ssh.Session) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			// ignored: channel close is best-effort cleanup after command completion.
			_ = session.Close()
			m.mu.Lock()
			m.active--
			m.cond.Broadcast()
			m.mu.Unlock()
		})
	}
}

func (m *managedConn) handleSessionOpenError(err error) (equipment.Code, bool) {
	var openErr *ssh.OpenChannelError
	isRejected := errors.As(err, &openErr)
	m.mu.Lock()
	wasConcurrent := m.active > 1 || m.serialized
	m.active--
	if isRejected && wasConcurrent {
		first := !m.serialized
		m.serialized = true
		m.cond.Broadcast()
		m.mu.Unlock()
		if first {
			log.Printf("routerssh conn event=channel_refused device=%s", m.deviceID)
		}
		return equipment.OK, true
	}
	m.cond.Broadcast()
	m.mu.Unlock()
	if isRejected && openErr.Reason == ssh.Prohibited {
		return equipment.RadioCodeRemotePermissionDenied, false
	}
	m.close("lost")
	return equipment.RadioCodeSSHConnectionLost, false
}

func runOnManagedConn(
	ctx context.Context,
	mc *managedConn,
	command string,
	budget *outputBudget,
) (string, string, equipment.Code, error) {
	session, release, code := mc.openSession(ctx)
	if code != equipment.OK {
		return "", "", code, nil
	}
	closeSess := func() {
		// ignored: overflow closes only this SSH channel.
		_ = session.Close()
	}
	out := &limitedOutput{budget: budget, onOverflow: closeSess}
	stderr := &limitedOutput{budget: budget, onOverflow: closeSess}
	session.Stdout, session.Stderr = out, stderr
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()
	select {
	case runErr := <-done:
		release()
		return out.buf.String(), stderr.buf.String(), equipment.OK, runErr
	case <-ctx.Done():
		// ignored: cancel closes only this SSH channel.
		_ = session.Close()
		mc.finishCancelledRun(done, release)
		code := contextErrorCode(ctx)
		if code == equipment.RadioCodeDeadlineExceeded {
			stdout, errout := snapshotCommandOutput(out, stderr)
			return stdout, errout, code, nil
		}
		return "", "", code, nil
	}
}

func snapshotCommandOutput(stdout, stderr *limitedOutput) (string, string) {
	// The command writer may still be draining the channel after cancellation.
	stdout.budget.mu.Lock()
	defer stdout.budget.mu.Unlock()
	return stdout.buf.String(), stderr.buf.String()
}

func (m *managedConn) finishCancelledRun(done <-chan error, release func()) {
	timer := time.NewTimer(200 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-done:
		release()
	case <-timer.C:
		if !m.probeTransport(keepaliveProbeTimeout) {
			m.close("keepalive_timeout")
			<-done
			release()
			return
		}
		go func() {
			<-done
			release()
		}()
	}
}

func isTransportDropError(mc *managedConn, err error) bool {
	if mc != nil && mc.isClosed() {
		return true
	}
	if err == nil {
		return false
	}
	var exitErr *ssh.ExitError
	var missingErr *ssh.ExitMissingError
	if errors.As(err, &exitErr) || errors.As(err, &missingErr) {
		return false
	}
	var netErr net.Error
	return errors.Is(err, io.EOF) || errors.As(err, &netErr)
}

func contextErrorCode(ctx context.Context) equipment.Code {
	if ctx.Err() == context.DeadlineExceeded {
		return equipment.RadioCodeDeadlineExceeded
	}
	return equipment.Cancelled
}

func logConnDialFailure(deviceID string, code equipment.Code) {
	switch code {
	case equipment.RadioCodeRemoteAuthFailed:
		log.Printf("routerssh conn event=auth_failed device=%s reason=refused", deviceID)
	}
}

func readFaultFromCode(code equipment.Code) pulse.ReadFault {
	switch code {
	case equipment.OK:
		return pulse.ReadOK
	case equipment.RadioCodeRemoteAuthFailed:
		return pulse.ReadRefused
	case equipment.TrustChanged:
		return pulse.ReadKeyChanged
	case equipment.RadioCodeSSHNegotiationFailed:
		return pulse.ReadNegotiationFailed
	case equipment.RadioCodeSSHAuthMethodUnsupported:
		return pulse.ReadAuthMethodUnsupported
	default:
		return pulse.ReadLost
	}
}
