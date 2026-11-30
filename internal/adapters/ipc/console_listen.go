package ipc

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
)

// AttachConsole gives long-running streams their own admission and keeps
// their lifetime under the same daemon lock and shutdown as request IPC.
func AttachConsole(s *Server, hooks InspectHooks, record terminalRecorder) error {
	path := filepath.Join(s.dir, consoleSocket)
	if err := removeStaleConsole(path, s.uid); err != nil {
		return err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	if err = os.Chmod(path, 0600); err != nil {
		return errors.Join(err, l.Close())
	}
	server := &consoleServer{
		daemon: s, hooks: hooks, record: record,
		terminals: make(chan struct{}, 4), pings: make(chan struct{}, 4), handshakes: make(chan struct{}, 8),
	}
	s.consoleCapability = server
	s.StartBackground(func(ctx context.Context) { server.serve(ctx, l) })
	return nil
}

func removeStaleConsole(path string, uid uint32) error {
	// ignored: only existence and permissions checked below are needed.
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	// ignored: the socket file only needs to pass owner and mode validation.
	if _, err := privateFile(path, uid, os.ModeSocket); err != nil {
		return err
	}
	return os.Remove(path)
}

type consoleServer struct {
	daemon     *Server
	hooks      InspectHooks
	record     terminalRecorder
	terminals  chan struct{}
	pings      chan struct{}
	handshakes chan struct{}
}

func (s *consoleServer) serve(ctx context.Context, listener *net.UnixListener) {
	stop := context.AfterFunc(ctx, func() {
		// ignored: redundant close during daemon shutdown.
		_ = listener.Close()
	})
	defer stop()
	var active sync.WaitGroup
	defer active.Wait()
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		select {
		case s.handshakes <- struct{}{}:
		default:
			// ignored: rejected streams have received no authorization.
			_ = conn.Close()
			continue
		}
		active.Add(1)
		go func() {
			defer active.Done()
			release := sync.OnceFunc(func() { <-s.handshakes })
			defer release()
			s.handle(ctx, conn, release)
		}()
	}
}
