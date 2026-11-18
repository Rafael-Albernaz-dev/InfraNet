package radioparse

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	goldenColonPattern = regexp.MustCompile(
		`(?im)^([ \t]*(?:ssid|identity|last-ip|comment|device name|serial-number)[ \t]*:)([^\r\n]*)$`,
	)
	goldenMACPattern = regexp.MustCompile(`(?:[0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}`)
)

// AnonymizeRadioGolden masks client identities, MACs, SSIDs, comments, and IPs
// while preserving line structure and RouterOS \XX escape sequences.
func AnonymizeRadioGolden(raw string) string {
	step1 := anonymizeGoldenTokens(raw)
	step2 := anonymizeGoldenColonLines(step1)
	return anonymizeGoldenMACs(step2)
}

func anonymizeGoldenTokens(raw string) string {
	var out strings.Builder
	out.Grow(len(raw))
	clientSeq := 0
	for i := 0; i < len(raw); {
		if raw[i] == '"' {
			end := scanQuotedEnd(raw, i)
			out.WriteString(raw[i:end])
			i = end
			continue
		}
		if strings.HasPrefix(raw[i:], ";;;") && isCommentLinePrefix(raw, i) {
			out.WriteString(";;; [omitido]")
			i = skipToLineEnd(raw, i)
			continue
		}
		if key, eqEnd, ok := matchMaskedAssign(raw, i); ok {
			out.WriteString(key)
			out.WriteByte('=')
			val, next := formatMaskedValue(key, raw, eqEnd, &clientSeq)
			out.WriteString(val)
			i = next
			continue
		}
		out.WriteByte(raw[i])
		i++
	}
	return out.String()
}

func isCommentLinePrefix(raw string, pos int) bool {
	start := strings.LastIndexByte(raw[:pos], '\n') + 1
	for _, b := range []byte(raw[start:pos]) {
		isSpace := b == ' ' || b == '\t'
		isDigit := b >= '0' && b <= '9'
		isFlag := b >= 'A' && b <= 'Z'
		if !isSpace && !isDigit && !isFlag {
			return false
		}
	}
	return true
}

func skipToLineEnd(raw string, i int) int {
	for i < len(raw) && raw[i] != '\r' && raw[i] != '\n' {
		i++
	}
	return i
}

func matchMaskedAssign(raw string, i int) (string, int, bool) {
	if i > 0 {
		prev := raw[i-1]
		if prev != ' ' && prev != '\t' && prev != '\r' && prev != '\n' && prev != ',' {
			return "", 0, false
		}
	}
	eq := strings.IndexByte(raw[i:], '=')
	if eq <= 0 || eq > 24 {
		return "", 0, false
	}
	key := raw[i : i+eq]
	if !isMaskedAssignKey(key) {
		return "", 0, false
	}
	return key, i + eq + 1, true
}

func isMaskedAssignKey(key string) bool {
	switch key {
	case "radio-name", "ssid", "essid", "comment", "last-ip", "identity",
		"deviceName", "deviceIp", "lanIpAddress", "wlanIpAddress":
		return true
	default:
		return false
	}
}

func isAirOSCSVKey(key string) bool {
	switch key {
	case "essid", "deviceName", "deviceIp", "lanIpAddress", "wlanIpAddress":
		return true
	default:
		return false
	}
}

func formatMaskedValue(key, raw string, start int, clientSeq *int) (string, int) {
	if start >= len(raw) {
		return "", start
	}
	quoted := raw[start] == '"'
	var inner string
	var end int
	if quoted {
		end = scanQuotedEnd(raw, start)
		closeIdx := end
		if closeIdx > start+1 && raw[closeIdx-1] == '"' {
			closeIdx--
		}
		inner = raw[start+1 : closeIdx]
	} else {
		end = scanUnquotedEnd(raw, start, isAirOSCSVKey(key))
		inner = raw[start:end]
	}
	if inner == "" {
		if quoted {
			return `""`, end
		}
		return "", end
	}
	if key == "radio-name" || key == "deviceName" {
		*clientSeq++
		return formatClientName(*clientSeq, inner, quoted, key == "radio-name"), end
	}
	if quoted {
		return `"[omitido]"`, end
	}
	return "[omitido]", end
}

func formatClientName(seq int, inner string, quoted, keepEscapes bool) string {
	base := fmt.Sprintf("cliente%02d", seq)
	esc := ""
	if keepEscapes {
		esc = extractRouterOSEscapes(inner)
	}
	if esc != "" {
		return `"` + base + "-" + esc + `"`
	}
	if quoted {
		return `"` + base + `"`
	}
	return base
}

func extractRouterOSEscapes(inner string) string {
	var esc strings.Builder
	for i := 0; i < len(inner); i++ {
		if inner[i] != '\\' || i+1 >= len(inner) {
			continue
		}
		if isRouterOSSimpleEscape(inner[i+1]) {
			esc.WriteString(inner[i : i+2])
			i++
			continue
		}
		if i+2 < len(inner) && isHexNibble(inner[i+1]) && isHexNibble(inner[i+2]) {
			esc.WriteString(inner[i : i+3])
			i += 2
		}
	}
	return esc.String()
}

func isRouterOSSimpleEscape(c byte) bool {
	// ignored: only escape recognition is needed, not the decoded byte.
	_, ok := routerOSSimpleEscape(c)
	return ok
}

func isHexNibble(c byte) bool {
	// ignored: only hex digit recognition is needed, not the nibble value.
	_, ok := hexNibble(c)
	return ok
}

func scanQuotedEnd(raw string, start int) int {
	for i := start + 1; i < len(raw); i++ {
		if raw[i] == '\\' {
			i++
			continue
		}
		if raw[i] == '"' {
			return i + 1
		}
	}
	return len(raw)
}

func scanUnquotedEnd(raw string, start int, stopComma bool) int {
	i := start
	for i < len(raw) {
		c := raw[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || (stopComma && c == ',') {
			break
		}
		i++
	}
	return i
}

func anonymizeGoldenColonLines(raw string) string {
	return goldenColonPattern.ReplaceAllStringFunc(raw, func(line string) string {
		idx := strings.IndexByte(line, ':')
		if idx < 0 {
			return line
		}
		return line[:idx+1] + " [omitido]"
	})
}

func anonymizeGoldenMACs(raw string) string {
	matches := goldenMACPattern.FindAllStringIndex(raw, -1)
	if len(matches) == 0 {
		return raw
	}
	mapping := map[string]string{}
	seq := 0
	var out strings.Builder
	out.Grow(len(raw))
	pos := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		if !isIsolatedMAC(raw, start, end) {
			continue
		}
		out.WriteString(raw[pos:start])
		upper := strings.ToUpper(raw[start:end])
		anon, ok := mapping[upper]
		if !ok {
			seq++
			anon = fmt.Sprintf("02:00:00:00:%02X:%02X", (seq>>8)&0xFF, seq&0xFF)
			mapping[upper] = anon
		}
		out.WriteString(anon)
		pos = end
	}
	out.WriteString(raw[pos:])
	return out.String()
}

func isIsolatedMAC(raw string, start, end int) bool {
	if start > 0 && isHexOrColon(raw[start-1]) {
		return false
	}
	if end < len(raw) && isHexOrColon(raw[end]) {
		return false
	}
	return true
}

func isHexOrColon(c byte) bool {
	return c == ':' || isHexNibble(c)
}
