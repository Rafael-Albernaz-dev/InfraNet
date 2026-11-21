package devicelog

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maskDots = "•••"
	maskMAC  = "••:••:••:••:••:••"
)

// Mask redacts subscriber identifiers (PPPoE/L2TP logins, comment/name/numbers values,
// positional command-echo targets, and MACs) before log lines leave the local desktop screen.
func Mask(message string) string {
	s := maskField(message, "password=")
	s = maskAngles(s)
	s = maskField(s, "comment=")
	s = maskField(s, "name=")
	s = maskField(s, "numbers=")
	s = maskCommandEchoes(s)
	s = maskMACs(s)
	return s
}

// MaskLogins applies both log redaction passes to one message.
func MaskLogins(message string, logins map[string]bool) string {
	return LoginMasker(logins)(message)
}

// LoginMasker builds the catalog lookup once for a batch of messages.
func LoginMasker(logins map[string]bool) func(string) string {
	unique := map[int]bool{}
	for login, included := range logins {
		if included && login != "" {
			unique[len(login)] = true
		}
	}
	if len(unique) == 0 {
		return Mask
	}
	lengths := make([]int, 0, len(unique))
	for n := range unique {
		lengths = append(lengths, n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(lengths)))
	return func(message string) string {
		return maskCatalogLogins(Mask(message), logins, lengths)
	}
}

func maskCatalogLogins(s string, logins map[string]bool, lengths []int) string {
	var b strings.Builder
	b.Grow(len(s))
	start := 0
	for i := range s {
		if i < start {
			continue
		}
		left, _ := utf8.DecodeLastRuneInString(s[:i]) // ignored: only the adjacent rune is required.
		if isLoginCharacter(left) {
			continue
		}
		if n := catalogLoginLength(s[i:], logins, lengths); n != 0 {
			b.WriteString(s[start:i])
			b.WriteString(maskDots)
			start = i + n
		}
	}
	b.WriteString(s[start:])
	return b.String()
}

func catalogLoginLength(s string, logins map[string]bool, lengths []int) int {
	for _, n := range lengths {
		if n > len(s) || !logins[s[:n]] {
			continue
		}
		right, _ := utf8.DecodeRuneInString(s[n:]) // ignored: only the adjacent rune is required.
		if !isLoginCharacter(right) {
			return n
		}
	}
	return 0
}

func isLoginCharacter(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

func maskAngles(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		open := strings.IndexByte(s[i:], '<')
		if open < 0 {
			b.WriteString(s[i:])
			break
		}
		b.WriteString(s[i : i+open])
		start := i + open + 1
		closeOff := strings.IndexByte(s[start:], '>')
		if closeOff < 0 {
			b.WriteString(s[i+open:])
			break
		}
		inner := s[start : start+closeOff]
		b.WriteByte('<')
		switch {
		case strings.HasPrefix(inner, "pppoe-"):
			b.WriteString("pppoe-" + maskDots)
		case strings.HasPrefix(inner, "l2tp-"):
			b.WriteString("l2tp-" + maskDots)
		default:
			b.WriteString(maskDots)
		}
		b.WriteByte('>')
		i = start + closeOff + 1
	}
	return b.String()
}

func maskField(s, key string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		off := strings.Index(s[i:], key)
		if off < 0 {
			b.WriteString(s[i:])
			break
		}
		pos := i + off
		if pos > 0 && !isFieldBoundary(s[pos-1]) {
			b.WriteString(s[i : pos+len(key)])
			i = pos + len(key)
			continue
		}
		b.WriteString(s[i : pos+len(key)])
		valStart := pos + len(key)
		if valStart < len(s) && s[valStart] == '"' {
			end := scanQuotedEnd(s, valStart+1)
			b.WriteString(`"` + maskDots + `"`)
			i = end
			continue
		}
		end := scanUnquotedEnd(s, valStart)
		rawVal := s[valStart:end]
		if key != "password=" && isRouterHexID(rawVal) {
			b.WriteString(rawVal)
		} else {
			b.WriteString(maskDots)
		}
		i = end
	}
	return b.String()
}

func isFieldBoundary(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '(' || ch == '[' || ch == ',' || ch == ';'
}

func scanQuotedEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '"' {
			return i + 1
		}
	}
	return len(s)
}

func scanUnquotedEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' || s[i] == ')' || s[i] == ']' || s[i] == ',' || s[i] == ';' {
			return i
		}
	}
	return len(s)
}

func maskCommandEchoes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		openOff := strings.IndexByte(s[i:], '(')
		if openOff < 0 {
			b.WriteString(s[i:])
			break
		}
		open := i + openOff
		b.WriteString(s[i:open])
		closeIdx := scanParenEnd(s, open+1)
		if closeIdx < 0 {
			b.WriteString(s[open:])
			break
		}
		b.WriteByte('(')
		b.WriteString(maskSingleCommandEcho(s[open+1 : closeIdx]))
		b.WriteByte(')')
		i = closeIdx + 1
	}
	return b.String()
}

func scanParenEnd(s string, start int) int {
	depth := 1
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '"':
			i = scanQuotedEnd(s, i+1) - 1
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func maskSingleCommandEcho(inner string) string {
	cmdStart := findCommandEchoStart(inner)
	if cmdStart < 0 {
		return inner
	}
	var b strings.Builder
	b.Grow(len(inner))
	b.WriteString(inner[:cmdStart])
	cmd := inner[cmdStart:]
	afterVerb := false
	for i := 0; i < len(cmd); {
		if cmd[i] == ' ' || cmd[i] == '\t' {
			b.WriteByte(cmd[i])
			i++
			continue
		}
		end := scanEchoTokenEnd(cmd, i)
		tok := cmd[i:end]
		if !afterVerb {
			b.WriteString(tok)
			if isCommandVerb(tok) {
				afterVerb = true
			}
		} else if shouldKeepEchoArg(tok) {
			b.WriteString(tok)
		} else {
			b.WriteString(maskDots)
		}
		i = end
	}
	return b.String()
}

func findCommandEchoStart(inner string) int {
	trimmed := strings.TrimLeft(inner, " \t")
	lead := len(inner) - len(trimmed)
	if strings.HasPrefix(trimmed, "/") {
		return lead
	}
	if id, rest, ok := strings.Cut(trimmed, "="); ok && isRouterHexID(strings.TrimSpace(id)) {
		restTrim := strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(restTrim, "/") {
			return len(inner) - len(restTrim)
		}
	}
	return -1
}

func scanEchoTokenEnd(cmd string, start int) int {
	if cmd[start] == '[' {
		depth := 0
		for i := start; i < len(cmd); i++ {
			if cmd[i] == '"' {
				i = scanQuotedEnd(cmd, i+1) - 1
				continue
			}
			if cmd[i] == '[' {
				depth++
			} else if cmd[i] == ']' {
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
		return len(cmd)
	}
	for i := start; i < len(cmd); i++ {
		if cmd[i] == '"' {
			i = scanQuotedEnd(cmd, i+1) - 1
			continue
		}
		if cmd[i] == ' ' || cmd[i] == '\t' {
			return i
		}
	}
	return len(cmd)
}

func isCommandVerb(tok string) bool {
	switch tok {
	case "set", "remove", "disable", "enable", "add", "unset", "reset", "comment", "move", "edit":
		return true
	default:
		return false
	}
}

func shouldKeepEchoArg(tok string) bool {
	if tok == maskDots || strings.HasPrefix(tok, "[") || isRouterHexID(tok) {
		return true
	}
	eq := strings.IndexByte(tok, '=')
	return eq > 0
}

func isRouterHexID(s string) bool {
	if len(s) < 2 || s[0] != '*' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isHexByte(s[i]) {
			return false
		}
	}
	return true
}

func maskMACs(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if isMACAt(s, i) {
			b.WriteString(maskMAC)
			i += 17
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func isMACAt(s string, i int) bool {
	if i+17 > len(s) {
		return false
	}
	if i > 0 && (isHexByte(s[i-1]) || s[i-1] == ':') {
		return false
	}
	if i+17 < len(s) && (isHexByte(s[i+17]) || s[i+17] == ':') {
		return false
	}
	for g := 0; g < 6; g++ {
		p := i + g*3
		if !isHexByte(s[p]) || !isHexByte(s[p+1]) {
			return false
		}
		if g < 5 && s[p+2] != ':' {
			return false
		}
	}
	return true
}

func isHexByte(ch byte) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}
