package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

type windowManager struct {
	wailsApp  *application.App
	icon      []byte
	mu        sync.Mutex
	seq       int
	secondary []*application.WebviewWindow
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
	trace := os.Getenv("INFRADESKTOP_DEV_MULTIWINDOW") == "1"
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

func openEquipmentSheetJS(target string) string {
	// ignored: string marshaling into JSON cannot fail.
	encoded, _ := json.Marshal(target)
	return fmt.Sprintf(`(function(target){
  if (window.__mwOpening) return;
  window.__mwOpening = true;
  var tries = 0;
  var timer = setInterval(function(){
    tries++;
    if (tries > 80) { clearInterval(timer); return; }
    var route = document.querySelector('[data-route]');
    if (route && route.dataset.route === 'overview') {
      var eq = document.querySelector('a[href="#equipamentos"]');
      if (eq) eq.click();
      return;
    }
    var rows = document.querySelectorAll('tbody tr');
    if (!rows.length) return;
    var picked = rows[0];
    if (target) {
      for (var i = 0; i < rows.length; i++) {
        if ((rows[i].textContent || '').indexOf(target) !== -1) { picked = rows[i]; break; }
      }
    }
    if (picked) {
      picked.dispatchEvent(new MouseEvent('dblclick', {bubbles: true, cancelable: true}));
      clearInterval(timer);
    }
  }, 150);
})(%s);`, string(encoded))
}

func (m *windowManager) openSecondaryWindow() {
	m.mu.Lock()
	m.seq++
	id := m.seq
	m.mu.Unlock()
	target := os.Getenv("INFRADESKTOP_DEV_MULTIWINDOW_DEVICE")
	title := "InfraNet — Ficha"
	if target != "" {
		title = "InfraNet — " + target
	}
	win := m.wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      fmt.Sprintf("equipment-%d", id),
		Title:     title,
		Width:     1120,
		Height:    760,
		MinWidth:  720,
		MinHeight: 600,
		JS:        openEquipmentSheetJS(target),
		Linux: application.LinuxWindow{
			Icon: m.icon,
		},
	})
	m.wireVisibility(win)
	win.RegisterHook(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		m.removeSecondary(win)
	})
	m.mu.Lock()
	m.secondary = append(m.secondary, win)
	m.mu.Unlock()
	win.Focus()
}

func (m *windowManager) removeSecondary(target *application.WebviewWindow) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.secondary[:0]
	for _, w := range m.secondary {
		if w != target {
			kept = append(kept, w)
		}
	}
	m.secondary = kept
}

func (m *windowManager) closeAllSecondary() {
	m.mu.Lock()
	windows := append([]*application.WebviewWindow(nil), m.secondary...)
	m.secondary = nil
	m.mu.Unlock()
	for _, w := range windows {
		w.Close()
	}
}
