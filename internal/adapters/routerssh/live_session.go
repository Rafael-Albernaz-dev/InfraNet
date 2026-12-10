package routerssh

import (
	"context"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/modules/pulse"
	"log"
	"net"
	"strconv"
	"sync"
	"time"
)

type liveSession struct {
	registrationMu   sync.Mutex
	reg              *Registry
	mc               *managedConn
	deviceID         string
	client           *ssh.Client
	conn             net.Conn
	previous         *equipment.PPObservation
	contextAt        time.Time
	logCursor        uint64
	logEmptyTimeouts int
	logPausedUntil   time.Time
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
	result, code := connectSSH(ctx, conn, connDialSpec{device: d, user: user, secret: secret}, false)
	secret = ""
	if code != equipment.OK {
		conn.Close()
		return nil, readFaultFromCode(code)
	}
	client := result.Client
	if !stop() || ctx.Err() != nil {
		client.Close()
		return nil, pulse.ReadLost
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		client.Close()
		return nil, pulse.ReadLost
	}
	return &liveSession{client: client, conn: conn, deviceID: registryDeviceKey(d)}, pulse.ReadOK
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
	devID := t.ID
	if devID == "" {
		devID = s.deviceID
	}
	output, fault, invalid := s.runLiveChecked(ctx, command, 4096)
	if fault != pulse.ReadOK {
		reason := "conexão perdida"
		if invalid {
			reason = "resposta inválida"
		}
		log.Printf("routerssh live event=read_failed device=%s reason=%s", devID, reason)
		return pulse.Reading{}, fault
	}
	reading, fault := deviceparse.ParseLiveReading(output)
	if fault != pulse.ReadOK {
		log.Printf("routerssh live event=read_failed device=%s reason=resposta inválida", devID)
		return reading, fault
	}
	reading.Started, reading.At = started, time.Now()
	if t.Role == equipment.RoleConcentrator {
		reading.Observation, reading.Tunnels, reading.PPPAt = s.readSessions(ctx)
	}
	reading.Health = s.readHealth(ctx)
	reading.Interfaces = s.readInterfaces(ctx)
	if t.Role == equipment.RoleAP {
		s.readAPRadio(ctx, &reading)
	}
	reading.Log = s.readLog(ctx, t.ID)
	reading.At = time.Now()
	return reading, pulse.ReadOK
}

const (
	liveLogWireLimit     = 64 * 1024
	liveLogTimeoutStreak = 3
	liveLogBackoff       = 10 * time.Minute
)

func (s *liveSession) readLog(ctx context.Context, targetID string) *equipment.DeviceLog {
	if time.Now().Before(s.logPausedUntil) {
		return nil
	}
	devID := targetID
	if devID == "" {
		devID = s.deviceID
	}
	parsed, ok := s.fetchLog(ctx, devID, s.logCursor)
	if !ok {
		return nil
	}
	if s.logCursor > 0 && parsed.MaxID < s.logCursor {
		s.logCursor = 0
		if parsed.MaxID > 0 {
			retry, retryOK := s.fetchLog(ctx, devID, 0)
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

func (s *liveSession) fetchLog(ctx context.Context, devID string, after uint64) (equipment.DeviceLog, bool) {
	started := time.Now()
	output, fault := s.runLiveLog(ctx, deviceparse.DeviceLogCommand(after), liveLogWireLimit)
	if fault == "timeout" {
		return s.recoverLiveLogTimeout(output, devID, started)
	}
	s.logEmptyTimeouts = 0
	if fault != "" {
		log.Printf("router log device=%s fault=%s ms=%d", devID, fault, time.Since(started).Milliseconds())
		return equipment.DeviceLog{}, false
	}
	parsed, code := deviceparse.ParseLiveLog(output)
	if code != equipment.OK {
		kind := "parse"
		if code == equipment.Limit {
			kind = "limit"
		}
		log.Printf("router log device=%s fault=%s ms=%d", devID, kind, time.Since(started).Milliseconds())
		return equipment.DeviceLog{}, false
	}
	return parsed, true
}

func (s *liveSession) recoverLiveLogTimeout(output, devID string, started time.Time) (equipment.DeviceLog, bool) {
	parsed, code := deviceparse.ParseLiveLogTruncated(output)
	log.Printf("router log device=%s fault=timeout lines=%d ms=%d", devID, len(parsed.Lines), time.Since(started).Milliseconds())
	if len(parsed.Lines) > 0 {
		s.logEmptyTimeouts = 0
	} else {
		s.logEmptyTimeouts++
		if s.logEmptyTimeouts == liveLogTimeoutStreak {
			s.logEmptyTimeouts = 0
			s.logPausedUntil = time.Now().Add(liveLogBackoff)
			log.Printf("router log device=%s fault=backoff", devID)
		}
	}
	return parsed, code == equipment.OK
}

func (s *liveSession) runLiveLog(ctx context.Context, command string, limit int) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if s.mc != nil {
		return s.runLiveLogManaged(ctx, command, limit)
	}
	session, err := s.client.NewSession()
	if err != nil {
		return liveLogOutput(ctx, "", "", true, false)
	}
	closeSess := func() {
		// ignored: timeout or overflow closes only this SSH session channel.
		_ = session.Close()
	}
	defer closeSess()
	budget := &outputBudget{limit: limit}
	stdout := &limitedOutput{budget: budget, onOverflow: closeSess}
	stderr := &limitedOutput{budget: budget, onOverflow: closeSess}
	session.Stdout, session.Stderr = stdout, stderr
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()
	var runErr error
	select {
	case runErr = <-done:
	case <-ctx.Done():
		closeSess()
	}
	out, errout := snapshotCommandOutput(stdout, stderr)
	return liveLogOutput(ctx, out, errout, runErr != nil, budget.overflowed())
}

func (s *liveSession) runLiveLogManaged(ctx context.Context, command string, limit int) (string, string) {
	budget := &outputBudget{limit: limit}
	out, errout, openCode, err := runOnManagedConn(ctx, s.mc, command, budget)
	if ctx.Err() == nil && (openCode == equipment.RadioCodeSSHConnectionLost || isTransportDropError(s.mc, err)) {
		s.reg.closeConn(s.deviceID, s.mc, "lost")
	}
	return liveLogOutput(ctx, out, errout, openCode != equipment.OK || err != nil, budget.overflowed())
}

func liveLogOutput(ctx context.Context, stdout, stderr string, failed, overflow bool) (string, string) {
	if overflow {
		return "", "limit"
	}
	if ctx.Err() == context.DeadlineExceeded {
		if stderr != "" {
			stdout = ""
		}
		return stdout, "timeout"
	}
	if ctx.Err() != nil {
		return "", "cancelled"
	}
	if failed || stderr != "" {
		return "", "ssh_error"
	}
	return stdout, ""
}

// readSessions never discards the device reading of the same cycle: a failed list
// returns no observation (the caller records a collection gap) and failed counters
// return no tunnels (averages wait for the next cycle).
func (s *liveSession) readSessions(ctx context.Context) (*equipment.PPObservation, []equipment.PPTunnel, time.Time) {
	output, fault := s.runLive(ctx, pppoeparse.PPPoECommand, equipment.PPWireBytes)
	observedAt := time.Now()
	if fault != pulse.ReadOK {
		return nil, nil, observedAt
	}
	observation, code := pppoeparse.ParsePPPoE(output)
	if code != equipment.OK || observation.Quality.Status != "complete" {
		return nil, nil, observedAt
	}
	pppoe.CarryObservationContext(s.previous, observation)
	countersBegin := time.Now()
	countersOut, countersFault := s.runLive(ctx, pppoeparse.PulseCountersCommand, equipment.PPWireBytes)
	countersEnd := time.Now()
	s.readSessionContext(ctx, observation)
	pppoe.CarryObservationContext(s.previous, observation)
	s.previous = observation
	if countersFault != pulse.ReadOK {
		return observation, nil, observedAt
	}
	tunnels, code := pppoeparse.ParsePulseCounters(countersOut)
	if code != equipment.OK {
		return observation, nil, observedAt
	}
	if s.reg != nil {
		sample := equipment.PPInterval{
			Known: true, Min: 0, Max: countersEnd.Sub(countersBegin).Nanoseconds(),
		}
		seeded := buildSeededTunnelsFromPulse(observation, tunnels, sample)
		s.reg.recordLiveCounters(s.deviceID, observation.Provenance.Version, countersBegin, seeded)
	}
	return observation, tunnels, observedAt
}
func (s *liveSession) runLive(ctx context.Context, command string, limit int) (string, pulse.ReadFault) {
	// ignored: Auxiliary callers only need the output and ReadFault classification.
	out, fault, _ := s.runLiveChecked(ctx, command, limit)
	return out, fault
}

func (s *liveSession) runLiveChecked(ctx context.Context, command string, limit int) (string, pulse.ReadFault, bool) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if s.mc != nil {
		return s.runLiveManaged(ctx, command, limit)
	}
	// ignored: WithTimeout always establishes a deadline.
	deadline, _ := ctx.Deadline()
	if err := s.conn.SetDeadline(deadline); err != nil {
		return "", pulse.ReadLost, false
	}
	stop := context.AfterFunc(ctx, func() { s.conn.Close() })
	defer stop()
	session, err := s.client.NewSession()
	if err != nil {
		return "", pulse.ReadLost, false
	}
	defer session.Close()
	budget := &outputBudget{conn: s.conn, limit: limit}
	stdout, stderr := &limitedOutput{budget: budget}, &limitedOutput{budget: budget}
	session.Stdout, session.Stderr = stdout, stderr
	err = session.Run(command)
	if budget.overflow || (err == nil && ctx.Err() == nil && stderr.buf.Len() != 0) {
		return "", pulse.ReadLost, true
	}
	if err != nil || ctx.Err() != nil {
		return "", pulse.ReadLost, false
	}
	if !stop() {
		return "", pulse.ReadLost, false
	}
	if err := s.conn.SetDeadline(time.Time{}); err != nil {
		return "", pulse.ReadLost, false
	}
	return stdout.buf.String(), pulse.ReadOK, false
}

func (s *liveSession) runLiveManaged(ctx context.Context, command string, limit int) (string, pulse.ReadFault, bool) {
	budget := &outputBudget{limit: limit}
	out, errout, openCode, err := runOnManagedConn(ctx, s.mc, command, budget)
	if openCode != equipment.OK || err != nil || ctx.Err() != nil || budget.overflowed() || len(errout) != 0 {
		if openCode == equipment.RadioCodeSSHConnectionLost || isTransportDropError(s.mc, err) {
			s.reg.closeConn(s.deviceID, s.mc, "lost")
			return "", pulse.ReadLost, false
		}
		invalid := budget.overflowed() || (openCode == equipment.OK && err == nil && ctx.Err() == nil && len(errout) != 0)
		return "", pulse.ReadLost, invalid
	}
	return out, pulse.ReadOK, false
}
