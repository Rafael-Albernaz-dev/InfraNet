package routerssh

import (
	"context"
	"io"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
)

type Interactive struct {
	session *ssh.Session
	stdin   io.WriteCloser
	conn    *managedConn
}

type InteractiveLogin struct {
	Device equipment.Device
	User   string
	Secret string
	Check  func() equipment.Code
}

func OpenInteractive(ctx context.Context, login InteractiveLogin, output io.Writer) (*Interactive, equipment.Code) {
	ctx, cancel := context.WithTimeout(ctx, equipment.QueryBudget)
	defer cancel()
	spec := connDialSpec{device: login.Device, user: login.User, secret: login.Secret, check: login.Check,
		budget: equipment.QueryBudget}
	// ignored: interactive connections keep no negotiation diagnostics or registry entry.
	conn, _, code := dialManagedConn(ctx, registryDeviceKey(login.Device), [32]byte{}, spec)
	login.Secret, spec.secret = "", ""
	if code != equipment.OK {
		return nil, code
	}
	stop := context.AfterFunc(ctx, func() { conn.close("terminal_start_cancelled") })
	defer stop()
	if code = login.Check(); code != equipment.OK {
		conn.close("terminal_scope_changed")
		return nil, code
	}
	session, err := setupInteractive(conn, output)
	if err != nil || !stop() {
		conn.close("terminal_start_failed")
		if ctx.Err() != nil {
			return nil, contextErrorCode(ctx)
		}
		return nil, equipment.RadioCodeSSHConnectionLost
	}
	return session, equipment.OK
}

func setupInteractive(conn *managedConn, output io.Writer) (*Interactive, error) {
	if tcp, ok := conn.conn.(*net.TCPConn); ok {
		err := tcp.SetKeepAliveConfig(net.KeepAliveConfig{Enable: true, Idle: 5 * time.Second, Interval: 3 * time.Second, Count: 3})
		if err != nil {
			return nil, err
		}
	}
	s, err := conn.client.NewSession()
	if err != nil {
		return nil, err
	}
	s.Stdout, s.Stderr = output, output
	stdin, err := s.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err = s.RequestPty("xterm-256color", 32, 120, ssh.TerminalModes{ssh.ECHO: 1}); err != nil {
		return nil, err
	}
	if err = s.Shell(); err != nil {
		return nil, err
	}
	return &Interactive{session: s, stdin: stdin, conn: conn}, nil
}

func (s *Interactive) Write(input []byte) (int, error) { return s.stdin.Write(input) }
func (s *Interactive) Resize(columns, rows int) error  { return s.session.WindowChange(rows, columns) }
func (s *Interactive) Wait() error                     { return s.session.Wait() }
func (s *Interactive) Close()                          { s.conn.close("terminal_end") }
