package routerssh

import (
	"context"
	"errors"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/modules/pulse"
	"net"
	"strconv"
	"strings"
	"time"
)

type liveSession struct {
	reg       *Registry
	mc        *managedConn
	deviceID  string
	client    *ssh.Client
	conn      net.Conn
	previous  *equipment.PPObservation
	contextAt time.Time
	logCursor uint64
}

// OpenLiveWithRegistry acquires or reuses the persistent SSH connection for d.
func OpenLiveWithRegistry(
	ctx context.Context, reg *Registry, d equipment.Device, user, secret string,
) (pulse.ReadSession, pulse.ReadFault) {
	defer func() { secret = "" }()
	if reg == nil {
		return OpenLive(ctx, d, user, secret)
	}
	// ignored: OpenLiveWithRegistry does not retain secret for inline reopen.
	mc, _, code := reg.acquire(ctx, d, user, secret, nil, 15*time.Second)
	secret = ""
	if code != equipment.OK {
		return nil, readFaultFromCode(code)
	}
	return &liveSession{reg: reg, mc: mc, deviceID: registryDeviceKey(d)}, pulse.ReadOK
}

// OpenLive owns a separate connection with a handshake deadline, never a cumulative read budget.
func OpenLive(ctx context.Context, d equipment.Device, user, secret string) (pulse.ReadSession, pulse.ReadFault) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	endpoint := net.JoinHostPort(d.Address, strconv.Itoa(d.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return nil, pulse.ReadLost
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	// ignored: WithTimeout always establishes a deadline.
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		conn.Close()
		return nil, pulse.ReadLost
	}
	client, fault := liveHandshake(conn, d, user, secret)
	secret = ""
	if fault != pulse.ReadOK {
		conn.Close()
		return nil, fault
	}
	if !stop() || ctx.Err() != nil {
		client.Close()
		return nil, pulse.ReadLost
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		client.Close()
		return nil, pulse.ReadLost
	}
	return &liveSession{client: client, conn: conn}, pulse.ReadOK
}
func liveHandshake(conn net.Conn, d equipment.Device, user, secret string) (*ssh.Client, pulse.ReadFault) {
	cfg := config(user)
	mismatch := false
	cfg.HostKeyCallback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if d.Fingerprint == "" || ssh.FingerprintSHA256(key) != d.Fingerprint {
			mismatch = true
			return errors.New("host key mismatch")
		}
		return nil
	}
	cfg.Auth = []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) { return secret, nil })}
	endpoint := net.JoinHostPort(d.Address, strconv.Itoa(d.Port))
	cc, channels, requests, err := ssh.NewClientConn(conn, endpoint, cfg)
	secret = ""
	cfg.Auth = nil
	if err != nil {
		return nil, liveConnectFault(err, mismatch)
	}
	return ssh.NewClient(cc, channels, requests), pulse.ReadOK
}
func liveConnectFault(err error, mismatch bool) pulse.ReadFault {
	if mismatch {
		return pulse.ReadKeyChanged
	}
	if strings.Contains(err.Error(), "unable to authenticate, attempted methods") {
		return pulse.ReadRefused
	}
	return pulse.ReadLost
}
func (s *liveSession) Close() {
	if s.reg != nil {
		s.reg.closeConn(s.deviceID, s.mc, "collector_closed")
		return
	}
	if s.client != nil {
		// ignored: Close terminates the standalone live session transport.
		_ = s.client.Close()
	}
}
func (s *liveSession) Read(ctx context.Context, t pulse.ReadTarget) (pulse.Reading, pulse.ReadFault) {
	command := deviceparse.LiveConcentratorScript
	switch t.Role {
	case equipment.RoleConcentrator:
	case equipment.RoleAP:
		command = deviceparse.LiveAPScript
	default:
		return pulse.Reading{}, pulse.ReadLost
	}
	started := time.Now()
	output, fault := s.runLive(ctx, command, 4096)
	if fault != pulse.ReadOK {
		return pulse.Reading{}, fault
	}
	reading, fault := deviceparse.ParseLiveReading(output)
	if fault != pulse.ReadOK {
		return reading, fault
	}
	reading.Started, reading.At = started, time.Now()
	if t.Role == equipment.RoleConcentrator {
		reading.Observation, reading.Tunnels = s.readSessions(ctx)
		reading.Log = s.readLog(ctx)
		reading.At = time.Now()
	}
	return reading, pulse.ReadOK
}

const liveLogWireLimit = 64 * 1024

func (s *liveSession) readLog(ctx context.Context) *equipment.DeviceLog {
	parsed, ok := s.fetchLog(ctx, s.logCursor)
	if !ok {
		return nil
	}
	if s.logCursor > 0 && parsed.MaxID < s.logCursor {
		s.logCursor = 0
		if parsed.MaxID > 0 {
			retry, retryOK := s.fetchLog(ctx, 0)
			if !retryOK {
				return nil
			}
			parsed = retry
		}
	}
	if parsed.MaxID > s.logCursor {
		s.logCursor = parsed.MaxID
	}
	return &parsed
}

func (s *liveSession) fetchLog(ctx context.Context, after uint64) (equipment.DeviceLog, bool) {
	output, fault := s.runLive(ctx, deviceparse.LogCommand(after), liveLogWireLimit)
	if fault != pulse.ReadOK {
		return equipment.DeviceLog{}, false
	}
	parsed, code := deviceparse.ParseLiveLog(output)
	if code != equipment.OK {
		return equipment.DeviceLog{}, false
	}
	return parsed, true
}

// readSessions never discards the device reading of the same cycle: a failed list
// returns no observation (the caller records a collection gap) and failed counters
// return no tunnels (averages wait for the next cycle).
func (s *liveSession) readSessions(ctx context.Context) (*equipment.PPObservation, []equipment.PPTunnel) {
	output, fault := s.runLive(ctx, pppoeparse.PPPoECommand, equipment.PPWireBytes)
	if fault != pulse.ReadOK {
		return nil, nil
	}
	observation, code := pppoeparse.ParsePPPoE(output)
	if code != equipment.OK || observation.Quality.Status != "complete" {
		return nil, nil
	}
	pppoe.CarryObservationContext(s.previous, observation)
	countersBegin := time.Now()
	countersOut, countersFault := s.runLive(ctx, pppoeparse.PulseCountersCommand, equipment.PPWireBytes)
	countersEnd := time.Now()
	s.readSessionContext(ctx, observation)
	pppoe.CarryObservationContext(s.previous, observation)
	s.previous = observation
	if countersFault != pulse.ReadOK {
		return observation, nil
	}
	tunnels, code := pppoeparse.ParsePulseCounters(countersOut)
	if code != equipment.OK {
		return observation, nil
	}
	if s.reg != nil {
		sample := equipment.PPInterval{
			Known: true, Min: 0, Max: countersEnd.Sub(countersBegin).Nanoseconds(),
		}
		seeded := buildSeededTunnelsFromPulse(observation, tunnels, sample)
		s.reg.recordLiveCounters(s.deviceID, observation.Provenance.Version, countersBegin, seeded)
	}
	return observation, tunnels
}
func (s *liveSession) runLive(ctx context.Context, command string, limit int) (string, pulse.ReadFault) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if s.mc != nil {
		return s.runLiveManaged(ctx, command, limit)
	}
	// ignored: WithTimeout always establishes a deadline.
	deadline, _ := ctx.Deadline()
	if err := s.conn.SetDeadline(deadline); err != nil {
		return "", pulse.ReadLost
	}
	stop := context.AfterFunc(ctx, func() { s.conn.Close() })
	defer stop()
	session, err := s.client.NewSession()
	if err != nil {
		return "", pulse.ReadLost
	}
	defer session.Close()
	budget := &outputBudget{conn: s.conn, limit: limit}
	stdout, stderr := &limitedOutput{budget: budget}, &limitedOutput{budget: budget}
	session.Stdout, session.Stderr = stdout, stderr
	err = session.Run(command)
	if err != nil || ctx.Err() != nil || budget.overflow || stderr.buf.Len() != 0 {
		return "", pulse.ReadLost
	}
	if !stop() {
		return "", pulse.ReadLost
	}
	if err := s.conn.SetDeadline(time.Time{}); err != nil {
		return "", pulse.ReadLost
	}
	return stdout.buf.String(), pulse.ReadOK
}

func (s *liveSession) runLiveManaged(ctx context.Context, command string, limit int) (string, pulse.ReadFault) {
	budget := &outputBudget{limit: limit}
	out, errout, openCode, err := runOnManagedConn(ctx, s.mc, command, budget)
	if openCode != equipment.OK || err != nil || ctx.Err() != nil || budget.overflowed() || len(errout) != 0 {
		if openCode == equipment.RadioCodeSSHConnectionLost || isTransportDropError(s.mc, err) {
			s.reg.closeConn(s.deviceID, s.mc, "lost")
		}
		return "", pulse.ReadLost
	}
	return out, pulse.ReadOK
}
