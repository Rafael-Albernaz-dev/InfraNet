package ipc

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

const relaySocket = "collector.sock"
const relayIdle = 30 * time.Second

type collectorRelay struct {
	state     string
	relayUID  uint32
	bootstrap collectorBootstrap
	transfer  *collectorTransfer
	listener  *net.UnixListener
	mu        sync.Mutex
	conns     map[*net.UnixConn]relayConnection
	active    sync.WaitGroup
	slots     chan struct{}
}

type relayConnection struct {
	hello  relayHello
	cancel context.CancelFunc
}

type relayHello struct {
	Machine   string `json:"machine"`
	Invite    bool   `json:"invite,omitempty"`
	Bootstrap bool   `json:"bootstrap,omitempty"`
}

func (s *Server) EnableCollectorRelay(state string) error {
	bootstrap, err := readCollectorBootstrap(state, s.uid)
	if err != nil {
		return err
	}
	runtime, relayUID, socketMode, err := collectorRelayListener(s.dir, s.uid)
	if err != nil {
		return err
	}
	path := filepath.Join(runtime, relaySocket)
	if runtime == isolatedCollectorRuntime {
		if err := removeStaleRelaySocket(path, s.uid); err != nil {
			return err
		}
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	if err = os.Chmod(path, socketMode); err != nil {
		return errors.Join(err, l.Close())
	}
	r := &collectorRelay{
		state: state, relayUID: relayUID, bootstrap: bootstrap, transfer: s.collectorTransfer,
		listener: l, conns: make(map[*net.UnixConn]relayConnection), slots: make(chan struct{}, 32),
	}
	if err = r.syncKeys(context.Background(), s.account); err != nil {
		return errors.Join(err, l.Close())
	}
	s.collector = r
	s.StartBackground(func(ctx context.Context) { r.run(ctx, s) })
	s.StartBackground(func(ctx context.Context) { r.reconcileKeys(ctx, s.account) })
	return nil
}

func (r *collectorRelay) run(ctx context.Context, s *Server) {
	stop := context.AfterFunc(ctx, func() {
		r.listener.Close()
		r.mu.Lock()
		defer r.mu.Unlock()
		for conn := range r.conns {
			conn.Close()
		}
	})
	defer stop()
	defer r.active.Wait()
	for {
		conn, err := r.listener.AcceptUnix()
		if err != nil {
			return
		}
		select {
		case r.slots <- struct{}{}:
			r.active.Add(1)
			go r.serve(ctx, s, conn)
		default:
			conn.Close()
		}
	}
}

func (r *collectorRelay) serve(ctx context.Context, s *Server, conn *net.UnixConn) {
	defer r.active.Done()
	defer func() { <-r.slots }()
	defer conn.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	hello, peer, err := identifyRelay(conn, r.relayUID)
	if err != nil || !r.admit(ctx, s.account, conn, relayConnection{hello: hello, cancel: cancel}) {
		return
	}
	defer r.remove(conn)
	defer r.transfer.abortOwner(peer)
	if !hello.Invite && !hello.Bootstrap {
		peer = collectorRelayOwner(hello.Machine)
	}
	r.serveRequests(ctx, s, conn, hello, peer)
}

func (r *collectorRelay) serveRequests(
	ctx context.Context, s *Server, conn *net.UnixConn, hello relayHello, peer string,
) {
	ctx, cancel := context.WithCancel(ctx)
	var active sync.WaitGroup
	defer active.Wait()
	defer cancel()
	defer conn.Close()
	slots := make(chan struct{}, collectorRelayInFlight)
	writer := relayReplyWriter{conn: conn}

	for ctx.Err() == nil {
		if conn.SetReadDeadline(time.Now().Add(relayIdle)) != nil {
			return
		}
		body, err := readFrameLimit(conn, MaxBrandFrame)
		if err != nil {
			return
		}
		if r.tryConsole(ctx, s, conn, hello, body) {
			clear(body)
			return
		}
		q, code := validate(body)
		clear(body)
		reply := func() { writer.reply(ctx, s, hello, peer, q, code) }
		if parallelRelayRequest(hello, q, code) {
			select {
			case slots <- struct{}{}:
				active.Go(func() {
					defer func() { <-slots }()
					reply()
				})
			case <-ctx.Done():
				return
			}
			continue
		}
		active.Wait()
		reply()
		if hello.Invite || (hello.Bootstrap && !r.bootstrapAllowed(ctx, hello.Machine)) {
			return
		}
	}
}

func parallelRelayRequest(hello relayHello, q Request, code foundation.Code) bool {
	return code == foundation.OK && !hello.Invite && !hello.Bootstrap && (collectorParallelRead(q.Op) || collectorPriority(q.Op))
}

type relayReplyWriter struct {
	conn *net.UnixConn
	mu   sync.Mutex
}

func (w *relayReplyWriter) reply(
	ctx context.Context, s *Server, hello relayHello, peer string, q Request, code foundation.Code,
) {
	callCtx, cancel := context.WithTimeout(ctx, RequestBudget(q.Op))
	defer cancel()
	res := s.relayResponse(callCtx, hello, peer, q, code)
	w.mu.Lock()
	defer w.mu.Unlock()
	// ignored: the timeout above always gives this context a deadline.
	deadline, _ := callCtx.Deadline()
	if w.conn.SetWriteDeadline(deadline) != nil || writeFrameLimit(w.conn, res, clientFrameLimit(q.Op, true)) != nil {
		w.conn.Close()
	}
}

func collectorRelayOwner(machine string) string { return "collector:" + machine }

func (r *collectorRelay) hasOwner(owner string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, current := range r.conns {
		if collectorRelayOwner(current.hello.Machine) == owner {
			return true
		}
	}
	return false
}

func (r *collectorRelay) tryConsole(ctx context.Context, s *Server, c *net.UnixConn, relay relayHello, body []byte) bool {
	var hello consoleHello
	if relay.Invite || relay.Bootstrap || s.consoleCapability == nil || strict(body, &hello) != nil || !hello.valid() {
		return false
	}
	s.consoleCapability.relayConsole(ctx, c, hello, collectorRelayOwner(relay.Machine))
	return true
}

func identifyRelay(conn *net.UnixConn, uid uint32) (relayHello, string, error) {
	var hello relayHello
	owner, err := peerUID(conn)
	if err != nil || owner != uid || conn.SetDeadline(time.Now().Add(Budget)) != nil {
		return hello, "", errUnsafe
	}
	body, err := readFrameLimit(conn, 128)
	if err != nil {
		return hello, "", err
	}
	if strict(body, &hello) != nil || !validRelayMachine(hello.Machine) || (hello.Bootstrap && hello.Invite) {
		return hello, "", errProtocol
	}
	peer, err := peerOwner(conn)
	return hello, peer, err
}

func (r *collectorRelay) admit(ctx context.Context, svc *access.Service, conn *net.UnixConn, peer relayConnection) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	count := 0
	for _, current := range r.conns {
		if current.hello.Machine == peer.hello.Machine {
			count++
		}
	}
	if count >= 8 || !r.allowedIdentity(ctx, svc, peer.hello) {
		return false
	}
	r.conns[conn] = peer
	return true
}

func (r *collectorRelay) allowedIdentity(ctx context.Context, svc *access.Service, hello relayHello) bool {
	if hello.Bootstrap {
		return r.bootstrapAllowed(ctx, hello.Machine)
	}
	if hello.Invite {
		invites, code := svc.ActiveInvitations(ctx)
		return code == access.OK && allowedInvitation(invites, hello.Machine)
	}
	machines, code := svc.AuthorizedMachines(ctx)
	return code == access.OK && knownRelayMachine(machines, hello.Machine)
}

func (r *collectorRelay) remove(conn *net.UnixConn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.conns, conn)
}

func (r *collectorRelay) closeRevoked(ctx context.Context, svc *access.Service) {
	r.mu.Lock()
	defer r.mu.Unlock()
	// ignored: machine revocation leaves in-flight one-use invitation replies intact.
	machines, _, code := svc.CollectorSSHIdentities(ctx)
	for conn, current := range r.conns {
		who := current.hello
		if who.Bootstrap || who.Invite {
			// The invite that committed must deliver its receipt before its one-request relay ends.
			continue
		}
		if code != access.OK || !knownRelayMachine(machines, who.Machine) {
			current.cancel()
			conn.Close()
		}
	}

}

func knownRelayMachine(machines []access.Machine, id string) bool {
	for _, m := range machines {
		if m.ID == id {
			return true
		}
	}
	return false
}

func validRelayMachine(id string) bool {
	if len(id) != 64 || strings.ToLower(id) != id {
		return false
	}
	// ignored: only the validity of the hexadecimal machine identity is needed.
	_, err := hex.DecodeString(id)
	return err == nil
}

func (s *Server) relayResponse(
	ctx context.Context, hello relayHello, owner string, q Request, code foundation.Code,
) Response {
	res := Response{Version: 1, RequestID: q.RequestID, Code: code}
	if !validID(q.RequestID) {
		res.RequestID = ""
	}
	if code == foundation.OK && s.relayRequestAllowed(hello, q) {
		q.Capability, q.machineID = s.capability, hello.Machine
		if hello.Invite {
			q.invitationID = hello.Machine
		}
		if q.Op == "access.invite-redeem" {
			res = s.redeemCollectorRelay(ctx, q, owner)
		} else if q.Op == collectorInitializeOp {
			res = s.initializeCollectorRelay(ctx, q)
		} else if isCollectorTransfer(q.Op) {
			res = s.dispatchCollector(ctx, s.uid, q, owner, hello.Bootstrap)
		} else {
			res = s.dispatchAccess(ctx, s.uid, q, owner)
		}
	} else if code == foundation.OK {
		res.Code = foundation.Denied
	}
	return res
}

func (s *Server) relayRequestAllowed(hello relayHello, q Request) bool {
	if hello.Invite || hello.Bootstrap {
		return relayOperationAllowed(hello, q.Op)
	}
	st := s.ensureInspect()
	st.mu.Lock()
	session, inspector := st.sessions[q.Session]
	st.mu.Unlock()
	if inspector {
		return session.machine == hello.Machine && relayInspectorRead(q)
	}
	if q.Session == "" && (q.Op == "inspect.resume" || q.Op == "inspect.status") {
		return true
	}
	return relayOperationAllowed(hello, q.Op)
}

func relayInspectorRead(q Request) bool {
	switch q.Op {
	case "radio.start":
		return q.Radio != nil && q.Radio.Bind == nil
	case "inspect.status", "inspect.conns", "inspect.events", "inspect.log", "inspect.ssh", "inspect.view",
		"inspect.atlas-preview",
		"inspect.probe-start", "inspect.probe-status", "inspect.exec-start",
		"inspect.radio-golden-start", "inspect.radio-golden-status",
		"inventory.list", "inventory.get", "config.list",
		"pppoe.collect-start", "pppoe.collect-status", "pppoe.current", "pppoe.summary",
		"pppoe.ppp-list", "pppoe.read-start", "pppoe.read-status", "radio.status", "radio.current":
		return true
	default:
		return false
	}
}

func relayOperationAllowed(hello relayHello, op string) bool {
	if hello.Bootstrap {
		return op == "access.bootstrap" || op == "collector.status" || op == collectorInitializeOp || isCollectorImport(op)
	}
	if hello.Invite {
		return op == "access.invite-redeem"
	}
	if op == "collector.status" || op == "collector.health" || op == "collector.import-recover" {
		return true
	}
	switch op {
	case "access.register", "access.reset-begin", "access.reset-complete", "access.invite-redeem",
		collectorInitializeOp, "config.export", "config.download":
		return false
	default:
		return !isInspect(op) && !isCollectorTransfer(op)
	}
}

func RunCollectorRelay(runtime, machine string, invite, bootstrap bool, in, out *os.File) error {
	if !validRelayMachine(machine) || validateRelaySocket(runtime) != nil {
		return errUnsafe
	}
	path := filepath.Join(runtime, relaySocket)
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = writeFrameLimit(conn, relayHello{Machine: machine, Invite: invite, Bootstrap: bootstrap}, 128); err != nil {
		return err
	}
	return copyRelay(conn, in, out)
}

func copyRelay(conn *net.UnixConn, in io.Reader, out io.Writer) error {
	go func() {
		// ignored: the relay exposes only transfer success or failure.
		_, err := io.Copy(conn, in)
		if err != nil {
			conn.Close()
			return
		}
		conn.CloseWrite()
	}()
	// ignored: transport byte counts have no effect on an IPC frame.
	_, err := io.Copy(out, conn)
	return err
}
