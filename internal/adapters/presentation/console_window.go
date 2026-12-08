package presentation

import (
	"context"
	"net/netip"
	"net/url"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v3/pkg/application"
	"infradesktop/internal/modules/access"
)

type ConsoleWindowTarget struct {
	Device  string             `json:"device"`
	Name    string             `json:"name"`
	User    string             `json:"user,omitempty"`
	Address string             `json:"address,omitempty"`
	Via     string             `json:"via,omitempty"`
	Ping    *TerminalPingStart `json:"ping,omitempty"`
}

type consoleWindowScope struct{ profile, activation string }

type consoleWindowLease struct {
	scope       consoleWindowScope
	target      ConsoleWindowTarget
	owner       uint
	done        chan struct{}
	measurement *pingMeasurementFeed
}

func (a *App) OpenConsoleWindow(profile, activation string, target ConsoleWindowTarget) TerminalResult {
	path := target.route()
	if path == "" || profile == "" || activation == "" {
		return TerminalResult{Code: "INVALID_REQUEST"}
	}
	if target.Ping != nil && target.Ping.Row == "" {
		target.Via = a.devicePingOrigin()
	}
	id := uuid.NewString()
	if !a.terminals.reserveWindow(id, consoleWindowScope{profile, activation}, target) {
		return TerminalResult{Code: "LIMIT_EXCEEDED"}
	}
	code := a.OpenWindow(path + "?ticket=" + id)
	if code != "OK" {
		a.terminals.releaseWindow(id)
		return TerminalResult{Code: code}
	}
	return TerminalResult{Code: code, ID: id}
}

func (t ConsoleWindowTarget) route() string {
	if !access.ValidCompanyID(t.Device) || len(t.Name) > 80 || len(t.User) > 128 {
		return ""
	}
	if t.Ping == nil {
		return "terminal/" + t.Device
	}
	addr, err := netip.ParseAddr(t.Address)
	if err != nil || t.Ping.Device != t.Device || len(t.Via) > 160 {
		return ""
	}
	return "ping/" + url.PathEscape(addr.String())
}

func (t *terminalStreams) reserveWindow(id string, scope consoleWindowScope, target ConsoleWindowTarget) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	count := 0
	for _, entry := range t.windows {
		if (entry.target.Ping == nil) == (target.Ping == nil) {
			count++
		}
	}
	if count >= 4 {
		return false
	}
	if t.windows == nil {
		t.windows = make(map[string]consoleWindowLease)
	}
	entry := consoleWindowLease{scope: scope, target: target, done: make(chan struct{})}
	if target.Ping != nil && target.Ping.Row != "" && target.Ping.AP == "" {
		entry.measurement = &pingMeasurementFeed{changed: make(chan struct{})}
	}
	t.windows[id] = entry
	return true
}

func consoleCaller(ctx context.Context) application.Window {
	win, ok := ctx.Value(application.WindowKey).(application.Window)
	if !ok {
		return nil
	}
	return win
}

func (a *App) ConsoleWindowData(ctx context.Context, ticket, profile, activation string) *ConsoleWindowTarget {
	win := consoleCaller(ctx)
	if win == nil || win.Name() == "main" {
		return nil
	}
	t := &a.terminals
	t.mu.Lock()
	entry, ok := t.windows[ticket]
	if !ok || entry.scope != (consoleWindowScope{profile, activation}) || entry.owner != 0 && entry.owner != win.ID() {
		t.mu.Unlock()
		return nil
	}
	entry.owner = win.ID()
	t.windows[ticket] = entry
	t.mu.Unlock()
	if entry.target.Ping == nil {
		win.SetTitle("Terminal · " + entry.target.Name + " — InfraNet")
	} else {
		win.SetTitle("Ping · " + entry.target.Address + " — InfraNet")
	}
	return &entry.target
}

func (a *App) CloseConsoleWindow(ctx context.Context) {
	win := consoleCaller(ctx)
	if win == nil {
		return
	}
	if a.terminals.ownsWindow(win.ID()) {
		win.Close()
	}
}

func (t *terminalStreams) ownsWindow(owner uint) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ownsWindowLocked(owner)
}

func (t *terminalStreams) ownsWindowLocked(owner uint) bool {
	for _, entry := range t.windows {
		if entry.owner != 0 && entry.owner == owner {
			return true
		}
	}
	return false
}

// ReleaseConsoleWindow runs on native close even when the webview unloads
// before it can deliver a JavaScript cleanup request.
func ReleaseConsoleWindow(a *App, ticket string) {
	a.terminals.releaseWindow(ticket)
}

func (t *terminalStreams) releaseWindow(ticket string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.windows[ticket]
	if !ok {
		return
	}
	delete(t.windows, ticket)
	close(entry.done)
	for id, stream := range t.streams {
		if entry.owner != 0 && entry.owner == stream.owner {
			stream.close()
			delete(t.streams, id)
		}
	}
}

func (a *App) WaitConsoleWindow(ctx context.Context, ticket string) {
	t := &a.terminals
	t.mu.Lock()
	done := t.windows[ticket].done
	t.mu.Unlock()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}
