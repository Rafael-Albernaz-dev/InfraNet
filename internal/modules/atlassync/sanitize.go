package atlassync

import (
	"net/netip"
	"strings"
)

type Sanitizer struct {
	knownMACs  map[string]bool
	redactions int
}

func NewSanitizer(equipmentMACs []string) *Sanitizer {
	known := make(map[string]bool, len(equipmentMACs))
	for _, raw := range equipmentMACs {
		if hex := compactMAC(raw); hex != "" {
			known[hex] = true
		}
	}
	return &Sanitizer{knownMACs: known}
}

func (s *Sanitizer) Redactions() int {
	return s.redactions
}

func (s *Sanitizer) Sanitize(text string) string {
	if text == "" {
		return ""
	}
	var out strings.Builder
	out.Grow(len(text))
	i := 0
	for i < len(text) {
		if end, ok := s.matchSensitiveAt(text, i); ok {
			out.WriteString(RedactedPlaceholder)
			s.redactions++
			i = end
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

func (s *Sanitizer) matchSensitiveAt(text string, start int) (int, bool) {
	if start > 0 && isTokenChar(text[start-1]) {
		return 0, false
	}
	if end, ok := matchMACAt(text, start); ok {
		return end, true
	}
	if end, ok := s.matchCompactKnownMACAt(text, start); ok {
		return end, true
	}
	if end, ok := matchIPv4At(text, start); ok {
		return end, true
	}
	if end, ok := matchIPv6At(text, start); ok {
		return end, true
	}
	return 0, false
}

func matchMACAt(text string, start int) (int, bool) {
	if start+17 <= len(text) && isDelimitedMAC(text[start:start+17]) {
		if start+17 == len(text) || !isHexOrColon(text[start+17]) {
			return start + 17, true
		}
	}
	if start+14 <= len(text) && isCiscoMAC(text[start:start+14]) {
		if start+14 == len(text) || !isHexOrDot(text[start+14]) {
			return start + 14, true
		}
	}
	return 0, false
}

func (s *Sanitizer) matchCompactKnownMACAt(text string, start int) (int, bool) {
	if len(s.knownMACs) == 0 || start+12 > len(text) {
		return 0, false
	}
	if start+12 < len(text) && isTokenChar(text[start+12]) {
		return 0, false
	}
	chunk := text[start : start+12]
	for i := 0; i < 12; i++ {
		if !isHexByte(chunk[i]) {
			return 0, false
		}
	}
	if s.knownMACs[strings.ToUpper(chunk)] {
		return start + 12, true
	}
	return 0, false
}

func matchIPv4At(text string, start int) (int, bool) {
	if !isDigit(text[start]) {
		return 0, false
	}
	end := start
	dots := 0
	for end < len(text) && (isDigit(text[end]) || text[end] == '.') {
		if text[end] == '.' {
			dots++
		}
		end++
	}
	if dots != 3 {
		return 0, false
	}
	if end < len(text) && isTokenChar(text[end]) {
		return 0, false
	}
	addr, err := netip.ParseAddr(text[start:end])
	if err != nil || !addr.Is4() {
		return 0, false
	}
	return end, true
}

func matchIPv6At(text string, start int) (int, bool) {
	if !isHexByte(text[start]) && text[start] != ':' {
		return 0, false
	}
	end := start
	colons := 0
	for end < len(text) && (isHexByte(text[end]) || text[end] == ':' || text[end] == '.') {
		if text[end] == ':' {
			colons++
		}
		end++
	}
	if colons < 2 {
		return 0, false
	}
	if end < len(text) && isTokenChar(text[end]) {
		return 0, false
	}
	cand := text[start:end]
	if strings.HasSuffix(cand, ":") && !strings.HasSuffix(cand, "::") {
		cand = cand[:len(cand)-1]
		end--
	}
	addr, err := netip.ParseAddr(cand)
	if err != nil || !addr.Is6() {
		return 0, false
	}
	return end, true
}

func NormalizeMAC(raw string) string {
	hex := compactMAC(raw)
	if hex == "" {
		return ""
	}
	return hex[0:2] + ":" + hex[2:4] + ":" + hex[4:6] + ":" + hex[6:8] + ":" + hex[8:10] + ":" + hex[10:12]
}

func compactMAC(raw string) string {
	var b strings.Builder
	b.Grow(12)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == ':' || c == '-' || c == '.' || c == ' ' {
			continue
		}
		if !isHexByte(c) {
			return ""
		}
		b.WriteByte(upperASCII(c))
	}
	if b.Len() != 12 {
		return ""
	}
	return b.String()
}

func isDelimitedMAC(s string) bool {
	sep := s[2]
	if sep != ':' && sep != '-' {
		return false
	}
	for i := 0; i < 17; i++ {
		if i%3 == 2 {
			if s[i] != sep {
				return false
			}
			continue
		}
		if !isHexByte(s[i]) {
			return false
		}
	}
	return true
}

func isCiscoMAC(s string) bool {
	if s[4] != '.' || s[9] != '.' {
		return false
	}
	for i := 0; i < 14; i++ {
		if i == 4 || i == 9 {
			continue
		}
		if !isHexByte(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isHexByte(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func upperASCII(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}

func isTokenChar(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isHexOrColon(b byte) bool { return isHexByte(b) || b == ':' || b == '-' }
func isHexOrDot(b byte) bool   { return isHexByte(b) || b == '.' }
