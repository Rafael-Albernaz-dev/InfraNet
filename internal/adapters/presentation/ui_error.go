package presentation

import (
	"fmt"
	"infradesktop/internal/modules/devicelog"
	"io"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

const uiErrorWindow = 10 * time.Second

type uiErrorLog struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

var uiIPv4 = regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`)
var uiOtherMAC = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}(?:-[0-9a-f]{2}){5}|[0-9a-f]{4}(?:\.[0-9a-f]{4}){2})\b`)
var uiLocation = regexp.MustCompile(`:[0-9]+(?::[0-9]+)?$`)
var uiIPv6 = regexp.MustCompile(`[a-fA-F0-9:.]+(?:%[\w.-]+)?`)

func (a *App) ReportUIError(screen, block, name, message, stack string) {
	a.uiErrors.write(os.Stderr, time.Now(), uiErrorLine(screen, block, name, message, stack))
}

func uiErrorLine(screen, block, name, message, stack string) string {
	return fmt.Sprintf("ui error screen=%s block=%s name=%s message=%s stack=%s",
		uiField(screen, 80), uiField(block, 160), uiField(name, 80), uiField(message, 200), uiStack(stack))
}

func (l *uiErrorLog) write(out io.Writer, now time.Time, line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, at := range l.seen {
		if now.Sub(at) >= uiErrorWindow {
			delete(l.seen, key)
		}
	}
	if !l.seen[line].IsZero() {
		return
	}
	if l.seen == nil {
		l.seen = make(map[string]time.Time)
	}
	l.seen[line] = now
	// ignored: the process cannot report a failure of its own stderr through this binding.
	fmt.Fprintln(out, line)
}

func uiField(value string, limit int) string {
	value = uiOtherMAC.ReplaceAllString(devicelog.Mask(value), "••:••:••:••:••:••")
	value = uiIPv6.ReplaceAllStringFunc(value, func(token string) string {
		addr, err := netip.ParseAddr(strings.TrimRight(token, "."))
		if err == nil && addr.Is6() {
			return "•••"
		}
		return token
	})
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return ' '
		}
		return r
	}, value)
	runes := []rune(uiIPv4.ReplaceAllString(value, "•••"))
	return string(runes[:min(limit, len(runes))])
}

func uiStack(stack string) string {
	var frames []string
	for _, raw := range strings.Split(stack, "\n") {
		frame := strings.TrimSpace(raw)
		if !isUIStackFrame(frame) {
			continue
		}
		frames = append(frames, uiField(frame, 240))
		if len(frames) == 5 {
			break
		}
	}
	return strings.Join(frames, " | ")
}

func isUIStackFrame(frame string) bool {
	if strings.HasPrefix(frame, "at ") {
		return true
	}
	name, location, ok := strings.Cut(frame, "@")
	return ok && !strings.Contains(name, ":") && uiLocation.MatchString(location)
}
