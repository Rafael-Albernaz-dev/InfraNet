package routerssh

import (
	"context"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"
)

var (
	pingCountsPattern = regexp.MustCompile(`([0-9]+) packets transmitted, ([0-9]+) received`)
	pingRTTPattern    = regexp.MustCompile(`time[=<]([0-9.]+) ms`)
)

// Model A only. No remote loop is enabled without the real v6 channel-close
// proof. Each command has its own three-second deadline, on one pinned socket.
type radioSession struct {
	failure       *equipment.RadioFailure
	ctx           context.Context
	cancel        context.CancelFunc
	conn          net.Conn
	client        *ssh.Client
	reg           *Registry
	mc            *managedConn
	check         func() equipment.Code
	d             equipment.Device
	family        equipment.RadioFamily
	serverVersion string
	link          *equipment.RadioLink
	initial       *equipment.RadioReading
	legacy        []string
	negotiated    []string
	once          sync.Once
	stop          func() bool
	probeMu       sync.Mutex
	probe         radioProbeState
	probeReady    chan struct{}
	probeExited   chan struct{}
}

type radioProbeState struct {
	load equipment.RadioLoad
	code equipment.Code
}

func (Adapter) OpenRadioSession(
	ctx context.Context, target equipment.RadioSessionTarget, user, secret string, check func() equipment.Code,
) (equipment.RadioReadSession, equipment.Code) {
	session, c := openRadioSession(ctx, radioOpenTarget{
		device: target.Device, user: user, secret: secret, family: target.Family, link: target.Link,
		check: check, probe: true,
	})
	if c != equipment.OK {
		return nil, c
	}
	return session, equipment.OK
}
func openRadioSession(ctx context.Context, target radioOpenTarget) (*radioSession, equipment.Code) {
	defer func() { target.secret = "" }()
	d, check := target.device, target.check
	if !admitsRadioSession(d.Role, target.family, target.link) {
		return nil, equipment.Invalid
	}

	if c := check(); c != equipment.OK {
		return nil, c
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(d.Address, strconv.Itoa(d.Port)))
	if e != nil {
		cancel()
		return nil, equipment.RadioCodeConnectFailed
	}
	r := &radioSession{ctx: ctx, cancel: cancel, conn: conn, check: check, d: d, family: target.family, link: target.link}
	r.stop = context.AfterFunc(ctx, func() { conn.Close() })
	// ignored: the session context still bounds the handshake if setting the socket deadline fails.
	_ = conn.SetDeadline(time.Now().Add(equipment.QueryBudget))
	result, code := connectSSH(ctx, conn, connDialSpec{device: d, user: target.user, secret: target.secret, check: check}, false)
	target.secret = ""
	if code != equipment.OK {
		r.Close()
		return nil, code
	}
	r.serverVersion = string(result.ServerVersion())
	r.client, r.legacy, r.negotiated = result.Client, result.legacy, result.negotiated
	// ignored: individual reads also have their own deadlines.
	_ = conn.SetDeadline(time.Time{})
	if c := check(); c != equipment.OK {
		r.Close()
		return nil, c
	}
	if d.Role == equipment.RoleAP && target.probe {
		r.startProbe()
	}
	return r, equipment.OK
}

func (r *radioSession) Close() {
	r.once.Do(func() {
		if r.stop != nil {
			r.stop()
		}
		r.cancel()
		if r.conn != nil {
			// ignored: close tears down standalone socket on session close.
			_ = r.conn.Close()
		}
	})
	if r.probeExited != nil {
		<-r.probeExited
	}
}

func parsePingProbe(out []byte) (int, int, []float64, equipment.Code) {
	counts := pingCountsPattern.FindSubmatch(out)
	if len(counts) != 3 {
		return 0, 0, nil, equipment.Partial
	}
	sent, sentErr := strconv.Atoi(string(counts[1]))
	received, recvErr := strconv.Atoi(string(counts[2]))
	var values []float64
	code := equipment.OK
	if sentErr != nil || recvErr != nil {
		code = equipment.Partial
	}
	for _, m := range pingRTTPattern.FindAllSubmatch(out, -1) {
		v, e := strconv.ParseFloat(string(m[1]), 64)
		if e != nil {
			code = equipment.Partial
		}
		values = append(values, v)
	}
	if sent != 1 || received < 0 || received > 1 || len(values) != received {
		code = equipment.Partial
	}
	return sent, received, values, code
}

// ICMP is local, one probe per second, no SSH observer or TCP probe. Results
// are consumed once and include loss and permission/parse failures explicitly.
func (r *radioSession) probeLoop() {
	defer close(r.probeExited)
	addr, addrErr := netip.ParseAddr(r.d.Address)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for r.ctx.Err() == nil {
		started := time.Now()
		sent, received := 0, 0
		var values []float64
		code := equipment.Invalid
		if addrErr == nil {
			p := exec.CommandContext(r.ctx, "/usr/bin/ping", "-n", "-c", "1", "-W", "1", "--", addr.String())
			p.Env = append(os.Environ(), "LC_ALL=C")
			// ignored: ping exits non-zero when packets are lost; stdout summary carries status.
			out, _ := p.Output()
			sent, received, values, code = parsePingProbe(out)
		}
		ended := time.Now()
		r.probeMu.Lock()
		load := &r.probe.load
		if load.Started.IsZero() {
			load.Started = started
		}
		load.Ended = ended
		load.PingSent += sent
		load.PingReceived += received
		load.PingRTT = append(load.PingRTT, values...)
		if code != equipment.OK {
			r.probe.code = code
		}
		r.probeMu.Unlock()
		select {
		case r.probeReady <- struct{}{}:
		default:
		}
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (r *radioSession) Probe() (equipment.RadioLoad, equipment.Code) {
	if r.probeReady == nil {
		return equipment.RadioLoad{}, equipment.Invalid
	}
	for {
		r.probeMu.Lock()
		value := r.probe
		if !value.load.Ended.IsZero() {
			r.probe = radioProbeState{}
			r.probeMu.Unlock()
			if value.code == "" {
				value.code = equipment.OK
			}
			return value.load, value.code
		}
		r.probeMu.Unlock()
		select {
		case <-r.ctx.Done():
			return equipment.RadioLoad{}, equipment.Cancelled
		case <-r.probeReady:
		}
	}
}

func (r *radioSession) run(command string) (string, float64, equipment.Code) {
	if c := r.check(); c != equipment.OK {
		r.Close()
		return "", 0, c
	}
	if r.ctx.Err() != nil {
		r.Close()
		return "", 0, equipment.Cancelled
	}
	if r.mc != nil {
		return r.runPooled(command)
	}
	return r.runStandalone(command)
}

func (r *radioSession) runStandalone(command string) (string, float64, equipment.Code) {
	started := time.Now()
	// ignored: per-command socket deadline bounds standalone radio read.
	_ = r.conn.SetDeadline(started.Add(3 * time.Second))
	s, e := r.client.NewSession()
	if e != nil {
		r.Close()
		return "", time.Since(started).Seconds(), equipment.RadioCodeSSHConnectionLost
	}
	defer s.Close()
	budget := &outputBudget{conn: r.conn, limit: equipment.PPWireBytes}
	out, errout := &limitedOutput{budget: budget}, &limitedOutput{budget: budget}
	s.Stdout, s.Stderr = out, errout
	e = s.Run(command)
	seconds := time.Since(started).Seconds()
	// ignored: clear socket deadline after command finishes.
	_ = r.conn.SetDeadline(time.Time{})
	return r.classifyRadioOutput(out.buf.String(), errout.buf.String(), e, budget.overflow, seconds)
}

func (r *radioSession) Initial() (*equipment.RadioReading, equipment.Code) {
	if r.initial != nil {
		return nil, equipment.Invalid
	}
	command, parse := radioparse.RadioAPCommand, radioparse.ParseRadioAP
	if r.family == equipment.RadioStandalone || r.family == equipment.RadioAuto {
		return r.identifyStandalone()
	}
	if r.family == equipment.RadioRouterOSWirelessV6 && r.link == nil && (r.d.Role == equipment.RoleCPE || r.d.Role == equipment.RolePTP) {
		command, parse = radioparse.RadioStationCommand, radioparse.ParseRadioStationV6
	}
	if r.family == equipment.RadioAirOSV6 {
		command, parse = radioparse.RadioAirOSCommand, radioparse.ParseRadioAirOS
	}
	if r.family == equipment.RadioIntelbrasWOM {
		command, parse = radioparse.RadioWOMCommand, radioparse.ParseRadioWOM
	}
	text, seconds, c := r.run(command)
	if c != equipment.OK {
		return &equipment.RadioReading{CommandSeconds: seconds, Failure: r.failure}, c
	}
	var reading *equipment.RadioReading
	if command == radioparse.RadioAPCommand {
		var ignored radioparse.IgnoredRadioMetrics
		reading, ignored, c = radioparse.ParseRadioAPWithIgnored(text)
		logIgnoredRadioMetrics(r.d.ID, ignored)
	} else {
		reading, c = parse(text)
	}
	if c != equipment.OK {
		r.Close()
		return reading, c
	}
	reading.CommandSeconds = seconds
	reading.Legacy = append([]string{}, r.legacy...)
	reading.Negotiated = append([]string{}, r.negotiated...)
	r.initial = reading
	return reading, equipment.OK
}

func (r *radioSession) Tick() (*equipment.RadioReading, equipment.Code) {
	if r.family == equipment.RadioRouterOSWirelessV6 && r.link == nil {
		return nil, equipment.Invalid
	}
	if r.initial == nil {
		r.initial = &equipment.RadioReading{Family: r.family, Perspective: "AP"}
	}
	command := radioparse.RadioAirOSCommand
	if r.family == equipment.RadioRouterOSWirelessV6 {
		command = radioparse.RadioAPTickCommand(r.link.MAC)
	}
	if r.family == equipment.RadioIntelbrasWOM {
		command = radioparse.RadioWOMTickCommand
	}
	text, seconds, c := r.run(command)
	if c != equipment.OK {
		return &equipment.RadioReading{CommandSeconds: seconds, Scope: "link-tick", Failure: r.failure}, c
	}
	var reading *equipment.RadioReading
	switch r.family {
	case equipment.RadioRouterOSWirelessV6:
		reading, c = radioparse.ParseRadioAPTick(text, r.initial, r.link)
	case equipment.RadioAirOSV6:
		reading, c = radioparse.ParseRadioAirOS(text)
	case equipment.RadioIntelbrasWOM:
		reading, c = radioparse.ParseRadioWOM(text)
	}
	if c != equipment.OK {
		if reading == nil {
			reading = &equipment.RadioReading{}
		}
		reading.CommandSeconds, reading.Scope = seconds, "link-tick"
		return reading, c
	}
	reading.CommandSeconds = seconds
	reading.Legacy = append([]string{}, r.legacy...)
	reading.Negotiated = append([]string{}, r.negotiated...)
	reading.Scope = "link-tick"
	if reading.WirelessMAC == "" {
		reading.WirelessMAC = r.initial.WirelessMAC
	}
	return reading, equipment.OK
}

func (a Adapter) ReadRadio(ctx context.Context,
	d equipment.Device,
	user,
	secret string,
	family equipment.RadioFamily,
	check func() equipment.Code) (*equipment.RadioReading,
	equipment.Code) {
	target := radioOpenTarget{device: d, user: user, secret: secret, family: family, check: check, probe: true}
	return a.readRadioInitial(ctx, target)
}

func (a Adapter) readRadioInitial(ctx context.Context, target radioOpenTarget) (*equipment.RadioReading, equipment.Code) {
	session, c := a.openRadioTarget(ctx, target)
	if c != equipment.OK {
		return a.readRadioWeb(ctx, target, c, "")
	}
	defer session.Close()
	r, c := session.Initial()
	if c == equipment.RadioCodeSSHConnectionLost && target.device.Role == equipment.RoleCPE && ctx.Err() == nil {
		return a.retryRadioInitial(ctx, target, session)
	}
	if c != equipment.OK {
		return r, c
	}
	if target.device.Role == equipment.RoleAP {
		load, probe := session.Probe()
		if probe == equipment.OK && len(load.PingRTT) > 0 {
			r.PingRTT = &load.PingRTT[len(load.PingRTT)-1]
		}
	}
	return r, c
}

func (a Adapter) retryRadioInitial(ctx context.Context, target radioOpenTarget,
	failed *radioSession) (*equipment.RadioReading, equipment.Code) {
	failed.Close()
	if failed.reg != nil {
		failed.reg.closeConn(registryDeviceKey(target.device), failed.mc, "read_failed")
	}
	session, code := a.openRadioTarget(ctx, target)
	if code != equipment.OK {
		return a.readRadioWeb(ctx, target, code, equipment.RadioCodeSSHConnectionLost)
	}
	defer session.Close()
	return session.Initial()
}

func (a Adapter) ReadRadioIndex(ctx context.Context,
	d equipment.Device,
	user,
	secret string,
	check func() equipment.Code) (result []equipment.RadioIndexEntry, code equipment.Code) {
	var text string
	var seconds float64
	defer func() { logRegistrationRead(d.ID, seconds, len(text), code) }()
	if d.Role != equipment.RoleAP {
		return nil, equipment.Invalid
	}
	session, code := a.openRadioTarget(ctx, radioOpenTarget{
		device: d, user: user, secret: secret, family: equipment.RadioRouterOSWirelessV6, check: check, probe: false,
	})
	secret = ""
	if code != equipment.OK {
		return nil, code
	}
	defer session.Close()
	text, seconds, code = session.run(radioparse.RadioIndexCommand)
	if code != equipment.OK {
		return nil, code
	}
	return radioparse.ParseRadioIndex(text)
}

func logIgnoredRadioMetrics(deviceID string, ignored radioparse.IgnoredRadioMetrics) {
	for _, item := range ignored.Monitor {
		log.Printf("routerssh radio event=monitor_metric_ignored device=%s interface=%s field=%s",
			deviceID, item.Interface, item.Field)
	}
	for _, item := range ignored.Clients {
		log.Printf("routerssh radio event=client_metric_ignored device=%s interface=%s field=%s shape=%s",
			deviceID, item.Interface, item.Field, item.Shape)
	}
}
