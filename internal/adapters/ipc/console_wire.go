package ipc

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

const consoleSocket = "console.sock"

type TerminalStart struct {
	Device   string `json:"device"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

type PingStart struct {
	Device      string                     `json:"device"`
	Revision    uint64                     `json:"revision,omitempty"`
	Observation string                     `json:"observation,omitempty"`
	Row         string                     `json:"row,omitempty"`
	AP          string                     `json:"ap,omitempty"`
	Session     *equipment.SessionIdentity `json:"session,omitempty"`
}

type consoleHello struct {
	Revision   int            `json:"revision"`
	Capability string         `json:"capability"`
	Session    string         `json:"session"`
	Profile    string         `json:"profile"`
	Activation string         `json:"activation"`
	Terminal   *TerminalStart `json:"terminal,omitempty"`
	Ping       *PingStart     `json:"ping,omitempty"`
}

type ConsoleInfo struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Version    string `json:"version"`
	Credential string `json:"credential"`
}

type ConsoleEvent struct {
	Kind string          `json:"kind"`
	Code foundation.Code `json:"code,omitempty"`
	Data []byte          `json:"data,omitempty"`
	Info *ConsoleInfo    `json:"info,omitempty"`
}

type ConsoleInput struct {
	Kind    string `json:"kind"`
	Data    []byte `json:"data,omitempty"`
	Columns int    `json:"columns,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

type consoleWriter struct {
	conn        *net.UnixConn
	mu          sync.Mutex
	scopeEnding atomic.Bool
	pingReply   bool
}

func (w *consoleWriter) send(ev ConsoleEvent) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.conn.SetWriteDeadline(time.Now().Add(Budget)); err != nil {
		return err
	}
	return writeFrame(w.conn, ev)
}

func (w *consoleWriter) Write(b []byte) (int, error) {
	if err := w.send(ConsoleEvent{Kind: "output", Data: b}); err != nil {
		return 0, err
	}
	return len(b), nil
}
