package routerssh_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type fakeSSHServer struct {
	listener  net.Listener
	mu        sync.Mutex
	signer    ssh.Signer
	secret    string
	limitOne  bool
	dropNext  bool
	holdStart chan struct{}
	holdWait  chan struct{}
	handler   func(string) (string, bool)

	conns    atomic.Int32
	rejected atomic.Int32
	active   atomic.Int32
	liveConn net.Conn
	closed   chan struct{}
	wg       sync.WaitGroup
}

func startFakeSSHServer(t *testing.T, secret string, limitOne bool, handler func(string) (string, bool)) *fakeSSHServer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSSHServer{
		listener: ln, signer: signer, secret: secret, limitOne: limitOne,
		handler: handler, closed: make(chan struct{}),
	}
	s.wg.Add(1)
	go s.serve()
	t.Cleanup(s.Close)
	return s
}

func (s *fakeSSHServer) Port() int { return s.listener.Addr().(*net.TCPAddr).Port }

func (s *fakeSSHServer) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ssh.FingerprintSHA256(s.signer.PublicKey())
}

func (s *fakeSSHServer) Close() {
	select {
	case <-s.closed:
		return
	default:
		close(s.closed)
	}
	_ = s.listener.Close()
	s.mu.Lock()
	if s.liveConn != nil {
		_ = s.liveConn.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *fakeSSHServer) dropCurrent() {
	s.mu.Lock()
	c := s.liveConn
	s.liveConn = nil
	s.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

func (s *fakeSSHServer) rotateAuth(secret string, rotateKey bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secret = secret
	if rotateKey {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err == nil {
			if sig, e := ssh.NewSignerFromKey(key); e == nil {
				s.signer = sig
			}
		}
	}
}

func (s *fakeSSHServer) serve() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.conns.Add(1)
		s.mu.Lock()
		drop := s.dropNext
		s.liveConn = conn
		s.mu.Unlock()
		if drop {
			_ = conn.Close()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer func() { _ = conn.Close() }()
			s.handleConn(conn)
		}()
	}
}

func (s *fakeSSHServer) handleConn(conn net.Conn) {
	cfg := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-ROSSSH",
		PasswordCallback: func(meta ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			s.mu.Lock()
			want := s.secret
			s.mu.Unlock()
			if meta.User() != "reader" || string(pass) != want {
				return nil, fmt.Errorf("denied")
			}
			return nil, nil
		},
	}
	s.mu.Lock()
	signer := s.signer
	s.mu.Unlock()
	cfg.AddHostKey(signer)
	peer, channels, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer func() { _ = peer.Close() }()
	go ssh.DiscardRequests(reqs)
	for chReq := range channels {
		if chReq.ChannelType() != "session" {
			_ = chReq.Reject(ssh.Prohibited, "only session")
			continue
		}
		if s.limitOne && s.active.Load() > 0 {
			s.rejected.Add(1)
			_ = chReq.Reject(ssh.ResourceShortage, "channel limit")
			continue
		}
		ch, chReqs, err := chReq.Accept()
		if err != nil {
			continue
		}
		s.active.Add(1)
		s.wg.Add(1)
		go s.runSession(ch, chReqs)
	}
}

func (s *fakeSSHServer) runSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer s.wg.Done()
	defer s.active.Add(-1)
	defer func() { _ = ch.Close() }()
	for req := range reqs {
		if req.Type != "exec" {
			_ = req.Reply(false, nil)
			continue
		}
		var cmd struct{ Command string }
		if ssh.Unmarshal(req.Payload, &cmd) != nil {
			_ = req.Reply(false, nil)
			return
		}
		_ = req.Reply(true, nil)
		s.maybeHold(cmd.Command)
		out, ok := s.handler(cmd.Command)
		status := uint32(0)
		if !ok {
			status = 1
		}
		_, _ = ch.Write([]byte(out))
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
		return
	}
}

func (s *fakeSSHServer) maybeHold(command string) {
	s.mu.Lock()
	start, wait := s.holdStart, s.holdWait
	s.mu.Unlock()
	if start != nil && command == deviceparse.IdentityCommand {
		select {
		case <-start:
		default:
			close(start)
		}
		<-wait
	}
}

func registryCommandHandler(cmd string) (string, bool) {
	switch {
	case cmd == deviceparse.IdentityCommand:
		return "identity=CCR-PILOT\r\n", true
	case cmd == deviceparse.ResourceCommand:
		return "version=7.26 (stable)\r\nboard=RB4011\r\nuptime=1d2h\r\ncpu=8\r\nfree=1024\r\ntotal=2048\r\ndone\r\n", true
	case cmd == deviceparse.InterfacesCommand:
		return "eligible=1\ndynamic=0\nname=ether1\ntype=ether\nrunning=true\ndisabled=false\nend\ndone\n", true
	case cmd == pppoeparse.PPPoECommand:
		return "H\t1\t0\t7.26\t1d2h\nZ\t0\tcomplete\t1d2h\n", true
	case cmd == pppoeparse.PulseCountersCommand:
		return "Z\t0\n", true
	case cmd == pppoeparse.PPHealthFirstCommand || cmd == pppoeparse.PPHealthCommand:
		return "N\t1\t7.26\t1d2h\ttrue\ttrue\nZ\t0\tcomplete\t1d2h\n", true
	case cmd == pppoeparse.PPPCatalogCommand:
		return "P\t1\nZ\t0\tfalse\n", true
	case cmd == "/export show-sensitive" || cmd == "/export":
		return "# routeros\n/system identity set name=CCR-PILOT\n", true
	case strings.Contains(cmd, "/log find"):
		return "C\t=2026-11-19\t=12:00:00\t=-10800\nZ\t0\t*0\tfalse\n", true
	case strings.Contains(cmd, `:put ("L\t1\t"`):
		return "L\t1\t1d2h\t8\t0\tCCR-PILOT\r\n", true
	case strings.Contains(cmd, `:put ("B\t1\t"`):
		return "B\t1\t7.26\t1d2h\t8\nT\t*1\t<pppoe-u1>\tu1\t02:00:00:00:00:01\t198.51.100.1\t1h\t1000\t2000\nZ\t1\tcomplete\t1d2h\n", true
	}
	return "", false
}

type syncLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLogs(t *testing.T) *syncLogBuffer {
	t.Helper()
	buf := &syncLogBuffer{}
	prevOut := log.Writer()
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(prevOut) })
	return buf
}

func TestRegistryReusesCollectorConnectionForAllReadings(t *testing.T) {
	srv := startFakeSSHServer(t, "secret-1", false, registryCommandHandler)
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{
		ID: "dev-1", Role: equipment.RoleConcentrator, Active: true, Transport: equipment.TransportSSH,
		Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint(),
		Result: &equipment.Observation{Version: "7.26", Family: string(equipment.RouterFamilyV6)},
	}
	live, fault := routerssh.OpenLiveWithRegistry(context.Background(), reg, d, "reader", "secret-1")
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	defer live.Close()
	if _, f := live.Read(context.Background(), pulse.ReadTarget{Role: equipment.RoleConcentrator}); f != pulse.ReadOK {
		t.Fatal(f)
	}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }
	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	if _, c := adapter.CollectPPPoE(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	for _, scope := range []string{"health", equipment.PPPCatalogScope} {
		req := equipment.PPReadRequest{Device: d, User: "reader", Secret: "secret-1", Scope: scope, Check: okCheck}
		if _, c := adapter.ReadPP(context.Background(), req); c != equipment.OK {
			t.Fatal(scope, c)
		}
	}
	if _, c := adapter.ReadConfig(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	if srv.conns.Load() != 1 {
		t.Fatalf("expected 1 TCP/SSH connection, got %d", srv.conns.Load())
	}
}

func TestRegistryQueuesReadsWhenRouterRefusesSecondChannel(t *testing.T) {
	logs := captureLogs(t)
	srv := startFakeSSHServer(t, "secret-1", true, registryCommandHandler)
	srv.holdStart, srv.holdWait = make(chan struct{}), make(chan struct{})
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-queue", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }

	qRes := make(chan equipment.Code, 1)
	go func() {
		_, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck)
		qRes <- c
	}()
	<-srv.holdStart
	ppRes := make(chan equipment.Code, 1)
	go func() {
		_, c := adapter.CollectPPPoE(context.Background(), d, "reader", "secret-1", okCheck)
		ppRes <- c
	}()
	deadline := time.Now().Add(2 * time.Second)
	for srv.rejected.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	close(srv.holdWait)
	if c1, c2 := <-qRes, <-ppRes; c1 != equipment.OK || c2 != equipment.OK {
		t.Fatalf("queued reads failed: query=%s pppoe=%s", c1, c2)
	}
	if srv.conns.Load() != 1 || srv.rejected.Load() != 1 {
		t.Fatalf("expected 1 conn and 1 rejection, got conns=%d rejected=%d", srv.conns.Load(), srv.rejected.Load())
	}
	if !strings.Contains(logs.String(), "event=channel_refused device=dev-queue") {
		t.Fatalf("missing channel_refused log: %s", logs.String())
	}
}

func TestRegistryReopensOnceOnDropAndDoesNotLoop(t *testing.T) {
	logs := captureLogs(t)
	srv := startFakeSSHServer(t, "secret-1", false, registryCommandHandler)
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-drop", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }

	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	srv.dropCurrent()
	time.Sleep(30 * time.Millisecond)
	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatalf("expected reopen once and succeed, got %s", c)
	}
	if srv.conns.Load() != 2 {
		t.Fatalf("expected 2 connections after reopen, got %d", srv.conns.Load())
	}
	srv.mu.Lock()
	srv.dropNext = true
	srv.mu.Unlock()
	srv.dropCurrent()
	time.Sleep(30 * time.Millisecond)
	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c == equipment.OK {
		t.Fatal("expected failure when reopen fails")
	}
	if srv.conns.Load() != 3 {
		t.Fatalf("reconnection looped: expected 3 dials, got %d", srv.conns.Load())
	}
	if !strings.Contains(logs.String(), "event=reopen device=dev-drop reason=lost") {
		t.Fatalf("missing reopen log: %s", logs.String())
	}
}

func TestRegistryReopensOnChangedCredentialOrHostKeyAndLogsEvents(t *testing.T) {
	logs := captureLogs(t)
	srv := startFakeSSHServer(t, "secret-1", false, registryCommandHandler)
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-rot", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }

	if _, c := adapter.Query(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	srv.rotateAuth("secret-2", true)
	d.Fingerprint = srv.Fingerprint()
	if _, c := adapter.Query(context.Background(), d, "reader", "secret-2", okCheck); c != equipment.OK {
		t.Fatalf("expected reopen with new credential and key, got %s", c)
	}
	if srv.conns.Load() != 2 {
		t.Fatalf("expected 2 conns after credential/key rotation, got %d", srv.conns.Load())
	}
	if _, c := adapter.Query(context.Background(), d, "reader", "wrong-pass", okCheck); c != equipment.RadioCodeRemoteAuthFailed {
		t.Fatalf("expected auth failed, got %s", c)
	}
	out := logs.String()
	if strings.Contains(out, "secret-1") || strings.Contains(out, "secret-2") || strings.Contains(out, "wrong-pass") {
		t.Fatalf("secret leaked in logs: %s", out)
	}
	if !strings.Contains(out, "event=reopen device=dev-rot reason=config_changed") ||
		!strings.Contains(out, "event=auth_failed device=dev-rot") {
		t.Fatalf("missing expected lifecycle logs: %s", out)
	}
}

func TestMeterLogsFirstSampleUnderTwoSecondsOnOpenConnection(t *testing.T) {
	logs := captureLogs(t)
	srv := startFakeSSHServer(t, "secret-1", false, registryCommandHandler)
	reg := routerssh.NewRegistry()
	defer reg.Close()
	d := equipment.Device{ID: "dev-meter", Address: "127.0.0.1", Port: srv.Port(), Fingerprint: srv.Fingerprint()}
	adapter := routerssh.Adapter{Registry: reg}
	okCheck := func() equipment.Code { return equipment.OK }
	if _, c := adapter.CollectPPPoE(context.Background(), d, "reader", "secret-1", okCheck); c != equipment.OK {
		t.Fatal(c)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	target := &equipment.PPReadTarget{
		Observation: equipment.PPObservation{Provenance: equipment.PPProvenance{Version: "7.26"}},
		Rows:        []equipment.PPRow{{ID: "r1", RemoteID: "*1", Login: "u1", Address: "198.51.100.1"}},
	}
	req := equipment.PPReadRequest{
		Device: d, User: "reader", Secret: "secret-1", Scope: string(equipment.RadioLive), Target: target, Check: okCheck,
		Publish: func(r *equipment.PPReadResult) equipment.Code {
			cancel()
			return equipment.OK
		},
	}
	_, _ = adapter.ReadPP(ctx, req)
	if srv.conns.Load() != 1 {
		t.Fatalf("meter opened new SSH conn: %d", srv.conns.Load())
	}
	out := logs.String()
	if !strings.Contains(out, "meter event=first_sample device=dev-meter scope=live") {
		t.Fatalf("missing first_sample log: %s", out)
	}
	if strings.Contains(out, "secret-1") || strings.Contains(out, "198.51.100.1") {
		t.Fatalf("sensitive data leaked in log: %s", out)
	}
}
