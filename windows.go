package main

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const maxSecondaryWindows = 6

type trackedWindow struct {
	win       *application.WebviewWindow
	exempt    bool
	routePath string
}

type windowManager struct {
	wailsApp       *application.App
	icon           []byte
	mu             sync.Mutex
	seq            int
	releaseConsole func(string)
	secondary      []*trackedWindow
}

func isExemptWindowRoute(route string) bool {
	return strings.HasPrefix(route, "terminal/") || strings.HasPrefix(route, "ping/")
}

func defaultWindowTitle(route string) string {
	switch {
	case strings.HasPrefix(route, "terminal/"):
		return "Terminal — InfraNet"
	case strings.HasPrefix(route, "ping/"):
		return "Ping — InfraNet"
	case strings.HasPrefix(route, "sessao/"):
		return "Sessão PPPoE — InfraNet"
	case strings.HasPrefix(route, "ficha/"):
		return "Ficha — InfraNet"
	case route == "lixeira":
		return "Lixeira — InfraNet"
	case route == "grupos":
		return "Grupos — InfraNet"
	case route == "credenciais":
		return "Credenciais — InfraNet"
	case route == "eventos" || strings.HasPrefix(route, "eventos/"):
		return "Eventos — InfraNet"
	case route == "ppp" || strings.HasPrefix(route, "ppp/"):
		return "PPP — InfraNet"
	default:
		return "InfraNet"
	}
}

func visibilityJS(hidden bool) string {
	state := "visible"
	flag := "false"
	if hidden {
		state = "hidden"
		flag = "true"
	}
	return fmt.Sprintf(
		"Object.defineProperty(document,'visibilityState',{value:%q,configurable:true});"+
			"Object.defineProperty(document,'hidden',{value:%s,configurable:true});"+
			"document.dispatchEvent(new Event('visibilitychange'));",
		state, flag,
	)
}

func (m *windowManager) hasMultipleWindows() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.secondary) > 0
}

func (m *windowManager) wireVisibility(win *application.WebviewWindow) {
	trace := os.Getenv("INFRADESKTOP_TRACE_VISIBILITY") == "1"
	var seenFocus bool
	win.OnWindowEvent(events.Common.WindowLostFocus, func(_ *application.WindowEvent) {
		if !seenFocus && !m.hasMultipleWindows() {
			return
		}
		win.ExecJS(visibilityJS(true))
		if trace {
			fmt.Fprintf(os.Stderr, "mw:visibility window=%s state=hidden\n", win.Name())
		}
	})
	win.OnWindowEvent(events.Common.WindowFocus, func(_ *application.WindowEvent) {
		seenFocus = true
		win.ExecJS(visibilityJS(false))
		if trace {
			fmt.Fprintf(os.Stderr, "mw:visibility window=%s state=visible\n", win.Name())
		}
	})
}

func fitWindowToScreen(wailsApp *application.App, win *application.WebviewWindow) {
	screen, err := win.GetScreen()
	if err != nil || screen == nil {
		screen = wailsApp.Screen.GetPrimary()
	}
	if screen == nil {
		return
	}
	w := min(1440, max(720, screen.Size.Width-32))
	h := min(860, max(600, screen.Size.Height-100))
	win.SetSize(w, h)
	win.Center()
}

func (m *windowManager) countStandardLocked() int {
	n := 0
	for _, entry := range m.secondary {
		if !entry.exempt {
			n++
		}
	}
	return n
}

func (m *windowManager) OpenWindow(route string) string {
	clean := strings.TrimPrefix(strings.TrimSpace(route), "#")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || len(clean) > 512 || strings.ContainsAny(clean, "\r\n") {
		return "INVALID_REQUEST"
	}
	exempt := isExemptWindowRoute(clean)
	m.mu.Lock()
	if !exempt && m.countStandardLocked() >= maxSecondaryWindows {
		m.mu.Unlock()
		return "WINDOW_LIMIT"
	}
	m.seq++
	id := m.seq
	m.mu.Unlock()

	win := m.wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      fmt.Sprintf("secondary-%d", id),
		Title:     defaultWindowTitle(clean),
		URL:       "/#win:" + clean,
		Width:     1120,
		Height:    760,
		MinWidth:  720,
		MinHeight: 600,
		Linux: application.LinuxWindow{
			Icon: m.icon,
		},
	})
	entry := &trackedWindow{win: win, exempt: exempt, routePath: clean}
	m.wireVisibility(win)
	win.RegisterHook(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		m.removeSecondary(win)
		m.releaseConsoleRoute(clean)
	})
	m.mu.Lock()
	m.secondary = append(m.secondary, entry)
	m.mu.Unlock()
	win.Focus()
	return "OK"
}

func (m *windowManager) SetCurrentTitle(title string) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" || len(trimmed) > 200 {
		return
	}
	if win := m.wailsApp.Window.Current(); win != nil {
		win.SetTitle(trimmed)
	}
}

func (m *windowManager) removeSecondary(target *application.WebviewWindow) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.secondary[:0]
	for _, entry := range m.secondary {
		if entry.win != target {
			kept = append(kept, entry)
		}
	}
	m.secondary = kept
}

func (m *windowManager) CloseAllSecondary() {
	m.mu.Lock()
	entries := append([]*trackedWindow(nil), m.secondary...)
	m.secondary = nil
	m.mu.Unlock()
	for _, entry := range entries {
		entry.win.Close()
	}
}

func (m *windowManager) releaseConsoleRoute(route string) {
	if !isExemptWindowRoute(route) || m.releaseConsole == nil {
		return
	}
	parsed, err := url.Parse(route)
	if err == nil {
		m.releaseConsole(parsed.Query().Get("ticket"))
	}
}
