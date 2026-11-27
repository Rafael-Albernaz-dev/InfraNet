package presentation

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

type terminalStream interface {
	next() TerminalEvent
	send(TerminalInput) bool
	close()
}

type terminalStreams struct {
	mu      sync.Mutex
	streams map[string]ownedTerminalStream
	windows map[string]consoleWindowLease
}

type ownedTerminalStream struct {
	terminalStream
	owner uint
}

type TerminalPingStart struct {
	Device      string                     `json:"device"`
	Revision    uint64                     `json:"revision,omitempty"`
	Observation string                     `json:"observation,omitempty"`
	Row         string                     `json:"row,omitempty"`
	AP          string                     `json:"ap,omitempty"`
	Session     *equipment.SessionIdentity `json:"session,omitempty"`
}

type TerminalInput struct {
	Kind    string `json:"kind"`
	Data    []byte `json:"data,omitempty"`
	Columns int    `json:"columns,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

type TerminalInfo struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Version    string `json:"version"`
	Credential string `json:"credential"`
}

type TerminalEvent struct {
	Kind string        `json:"kind"`
	Code string        `json:"code,omitempty"`
	Data []byte        `json:"data,omitempty"`
	Info *TerminalInfo `json:"info,omitempty"`
}

type TerminalResult struct {
	ID   string `json:"id,omitempty"`
	Code string `json:"code"`
}

func (t *terminalStreams) add(owner uint, stream terminalStream) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.ownsWindowLocked(owner) {
		stream.close()
		return ""
	}
	if t.streams == nil {
		t.streams = map[string]ownedTerminalStream{}
	}
	id := uuid.NewString()
	t.streams[id] = ownedTerminalStream{terminalStream: stream, owner: owner}
	return id
}

func (t *terminalStreams) get(id string) terminalStream {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.streams[id].terminalStream
}

func (t *terminalStreams) closeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, stream := range t.streams {
		stream.send(TerminalInput{Kind: "scope-end"})
		stream.close()
	}
	clear(t.streams)
}

func (a *App) TerminalNext(id string) TerminalEvent {
	stream := a.terminals.get(id)
	if stream == nil {
		return TerminalEvent{Kind: "ended", Code: "CANCELLED"}
	}
	event := stream.next()
	if event.Kind == "ended" {
		a.TerminalClose(id)
	}
	return event
}

func (a *App) TerminalSend(id string, input TerminalInput) bool {
	stream := a.terminals.get(id)
	return stream != nil && stream.send(input)
}

func (a *App) TerminalClose(id string) {
	t := &a.terminals
	t.mu.Lock()
	defer t.mu.Unlock()
	if stream, ok := t.streams[id]; ok {
		stream.close()
		delete(t.streams, id)
	}
}

func (a *App) terminalResult(ctx context.Context, stream terminalStream) TerminalResult {
	win := consoleCaller(ctx)
	if win == nil {
		stream.close()
		return TerminalResult{Code: "CANCELLED"}
	}
	id := a.terminals.add(win.ID(), stream)
	if id == "" {
		return TerminalResult{Code: "CANCELLED"}
	}
	return TerminalResult{Code: "OK", ID: id}
}
