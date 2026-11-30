package ipc

import (
	"context"
	"crypto/subtle"
	"net"
	"slices"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/terminal"
)

type consoleScope struct {
	uid     uint32
	account access.Command
	device  string
}

func (s *consoleServer) handle(parent context.Context, conn *net.UnixConn, release func()) {
	defer conn.Close()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		// ignored: closing the wire interrupts blocked reads/writes.
		_ = conn.Close()
	})
	defer stop()
	writer := &consoleWriter{conn: conn}
	hello, scope, code := s.authorizeHello(ctx, conn)
	s.runConsole(ctx, writer, hello, scope, code, release)
}

func (s *consoleServer) runConsole(ctx context.Context, writer *consoleWriter, hello consoleHello,
	scope consoleScope, code foundation.Code, release func(),
) {
	if code != foundation.OK {
		sendConsoleEnd(writer, code)
		return
	}
	select {
	case s.terminalSlots(hello) <- struct{}{}:
		defer func() { <-s.terminalSlots(hello) }()
	default:
		sendConsoleEnd(writer, foundation.Code(equipment.Limit))
		return
	}
	release()
	if err := writer.send(ConsoleEvent{Kind: "accepted"}); err != nil {
		return
	}
	if hello.Ping != nil {
		s.startPing(ctx, writer, scope, *hello.Ping)
		return
	}
	s.startTerminal(ctx, writer, scope, *hello.Terminal)
	hello.Terminal.Password = ""
}

func (s *consoleServer) relayConsole(ctx context.Context, conn *net.UnixConn, hello consoleHello, owner string) {
	code := foundation.Invalid
	scope := consoleScope{uid: s.daemon.uid, account: access.Command{
		Owner: owner, Session: hello.Session, Profile: hello.Profile, Activation: hello.Activation,
		ExpectedProfile: hello.Profile, ExpectedActivation: hello.Activation,
	}}
	if hello.valid() && hello.Revision == ProductRevision && conn.SetDeadline(time.Time{}) == nil {
		scope.device = hello.device()
		code = s.authorize(ctx, scope)
	}
	s.runConsole(ctx, &consoleWriter{conn: conn}, hello, scope, code, func() {})
}

func (s *consoleServer) authorizeHello(ctx context.Context, conn *net.UnixConn) (consoleHello, consoleScope, foundation.Code) {
	var hello consoleHello
	uid, err := peerUID(conn)
	if err != nil || uid != s.daemon.uid {
		return hello, consoleScope{}, foundation.Denied
	}
	if conn.SetReadDeadline(time.Now().Add(Budget)) != nil {
		return hello, consoleScope{}, foundation.Unavailable
	}
	body, err := readFrame(conn)
	if err != nil || strict(body, &hello) != nil {
		return hello, consoleScope{}, foundation.Invalid
	}
	if !hello.valid() || hello.Revision != ProductRevision {
		return hello, consoleScope{}, foundation.Invalid
	}
	owner, err := peerOwner(conn)
	if err != nil || subtle.ConstantTimeCompare([]byte(hello.Capability), []byte(s.daemon.capability)) != 1 {
		return hello, consoleScope{}, foundation.Denied
	}
	scope := consoleScope{uid: uid, device: hello.device(), account: access.Command{
		Owner: owner, Session: hello.Session, Profile: hello.Profile, Activation: hello.Activation,
		ExpectedProfile: hello.Profile, ExpectedActivation: hello.Activation,
	}}
	if conn.SetReadDeadline(time.Time{}) != nil {
		return hello, scope, foundation.Unavailable
	}
	return hello, scope, s.authorize(ctx, scope)
}

func (h consoleHello) device() string {
	if h.Ping != nil {
		return h.Ping.Device
	}
	return h.Terminal.Device
}

func (s *consoleServer) terminalSlots(hello consoleHello) chan struct{} {
	if hello.Ping != nil {
		return s.pings
	}
	return s.terminals
}

func (h consoleHello) valid() bool {
	if h.Ping != nil {
		return h.Terminal == nil && h.Ping.valid()
	}
	t := h.Terminal
	if t == nil {
		return false
	}
	if !access.ValidCompanyID(t.Device) || len(t.User) > 128 || len(t.Password) > 256 {
		return false
	}
	if t.User == "" {
		return t.Password == ""
	}
	return t.Password != "" && !strings.ContainsAny(t.User, "\r\n\x00\t")
}

func (s *consoleServer) authorize(ctx context.Context, scope consoleScope) foundation.Code {
	if s.daemon.collectorTransfer != nil && s.daemon.collector == nil {
		if paused, code := s.daemon.account.CollectionPaused(ctx); code != access.OK || paused {
			return foundation.Unavailable
		}
	}
	return foundation.Code(s.daemon.account.WithAuthorization(ctx, scope.uid, scope.account, func(uint64) access.Code {
		return access.OK
	}))
}

func sendConsoleEnd(w *consoleWriter, code foundation.Code) {
	// ignored: a closed window has no consumer for its final status.
	_ = w.send(ConsoleEvent{Kind: "ended", Code: code})
}

func (s *consoleServer) login(ctx context.Context, scope consoleScope, start TerminalStart) (
	routerssh.InteractiveLogin, *ConsoleInfo, equipment.Code,
) {
	t, code := s.hooks.ProbeStore.ReadPPTarget(ctx, scope.account.Profile, scope.device, start.User == "")
	if code != equipment.OK {
		return routerssh.InteractiveLogin{}, nil, code
	}
	if code = validateProbeTarget(t); code != equipment.OK {
		return routerssh.InteractiveLogin{}, nil, code
	}
	if routerssh.TerminalDialect(t.Device) == 0 {
		return routerssh.InteractiveLogin{}, nil, equipment.Invalid
	}
	login := routerssh.InteractiveLogin{Device: t.Device, User: start.User, Secret: start.Password}
	login.Check = func() equipment.Code { return s.checkTarget(ctx, scope, t) }
	credential := ""
	if login.User == "" {
		meta := t.Credential.Metadata
		credential = meta.Alias
		login.User = meta.User
		login.Secret, code = s.hooks.ProbeVault.Open(t.Installation, t.Company, meta.ID, meta.Revision, t.Credential.Envelope, t.Wrapped)
	}
	return login, &ConsoleInfo{Name: t.Device.Name, Address: t.Device.Address, Port: t.Device.Port,
		User: login.User, Version: terminalVersion(t.Device), Credential: credential}, code
}

func terminalVersion(d equipment.Device) string {
	if d.Result != nil {
		return d.Result.Version
	}
	return ""
}

func (s *consoleServer) checkTarget(ctx context.Context, scope consoleScope, expected equipment.PPTarget) equipment.Code {
	if code := s.authorize(ctx, scope); code != foundation.OK {
		return equipment.Code(code)
	}
	current, code := s.hooks.ProbeStore.ReadPPTarget(ctx, scope.account.Profile, scope.device, false)
	if code != equipment.OK {
		return code
	}
	if current.Device.Revision != expected.Device.Revision || current.Credential.Metadata.Revision != expected.Credential.Metadata.Revision ||
		current.Credential.Metadata.ID != expected.Credential.Metadata.ID || !slices.Equal(current.Wrapped, expected.Wrapped) {
		return equipment.Revision
	}
	return equipment.OK
}

func (s *consoleServer) startTerminal(ctx context.Context, w *consoleWriter, scope consoleScope, start TerminalStart) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	read := make(chan ConsoleInput)
	go receiveConsole(ctx, w, read, cancel)
	login, info, code := s.login(ctx, scope, start)
	start.Password = ""
	if code != equipment.OK {
		sendConsoleEnd(w, foundation.Code(code))
		return
	}
	audit := newConsoleAudit(s, ctx, scope, login.Device)
	activity := newConsoleActivity(w, audit)
	session, code := routerssh.OpenInteractive(ctx, login, activity)
	login.Secret = ""
	if code != equipment.OK {
		sendConsoleEnd(w, foundation.Code(code))
		return
	}
	opened := time.Now()
	code = equipment.Cancelled
	defer func() {
		session.Close()
		audit.close(opened, code)
	}()
	credential := info.Credential
	if credential == "" {
		credential = info.User
	}
	audit.record(terminal.Receipt{Kind: terminal.Opened, User: credential})
	if err := w.send(ConsoleEvent{Kind: "ready", Info: info}); err != nil {
		return
	}
	code = runTerminal(ctx, consoleRun{session: session, writer: w, activity: activity, check: login.Check, input: read, audit: audit})
	if w.scopeEnding.Load() {
		code = equipment.Changed
	}
	sendConsoleEnd(w, foundation.Code(code))
}

func receiveConsole(ctx context.Context, wire *consoleWriter, out chan<- ConsoleInput, cancel context.CancelFunc) {
	defer cancel()
	for ctx.Err() == nil {
		body, err := readFrame(wire.conn)
		var frame ConsoleInput
		if err != nil || strict(body, &frame) != nil || !validConsoleInput(frame) {
			return
		}
		if frame.Kind == "scope-end" {
			wire.scopeEnding.Store(true)
			return
		}
		select {
		case out <- frame:
		case <-ctx.Done():
			return
		}
	}
}

func validConsoleInput(frame ConsoleInput) bool {
	switch frame.Kind {
	case "input":
		return len(frame.Data) > 0 && len(frame.Data) <= 32*1024
	case "resize":
		return frame.Columns >= 2 && frame.Columns <= 500 && frame.Rows >= 2 && frame.Rows <= 500
	case "continue", "stop", "scope-end":
		return true
	default:
		return false
	}
}
