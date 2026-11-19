package pppoe

import (
	"infradesktop/internal/modules/equipment"
	"net/netip"
	"strings"
)

type blockedIPRange struct {
	start netip.Addr
	end   netip.Addr
}

type blockedMatcher struct {
	prefixes []netip.Prefix
	ranges   []blockedIPRange
	secrets  map[string]bool
}

func hasBloqName(name string) bool {
	return strings.Contains(strings.ToLower(name), "bloq")
}

// BlockedSecret reports whether a PPP secret's profile indicates a blocked client.
func BlockedSecret(entry equipment.PPPEntry) bool {
	return hasBloqName(entry.Profile)
}

// MarkBlocked flags ONLINE rows whose IP falls in a block pool and OFFLINE rows whose secret profile is blocked.
func MarkBlocked(rows []PPRow, catalog []equipment.PPPEntry) {
	matcher := buildBlockedMatcher(catalog)
	for i := range rows {
		rows[i].Blocked = false
		if rows[i].State == "OFFLINE" {
			rows[i].Blocked = matcher.secrets[rows[i].Login]
			continue
		}
		if rows[i].Address != "" {
			rows[i].Blocked = matcher.containsAddress(rows[i].Address)
		}
	}
}

func buildBlockedMatcher(catalog []equipment.PPPEntry) blockedMatcher {
	m := blockedMatcher{secrets: map[string]bool{}}
	blockedPools := map[string]bool{}
	for _, e := range catalog {
		if e.Kind == "profile" && hasBloqName(e.Name) {
			if remote := strings.TrimSpace(e.RemoteAddress); remote != "" {
				blockedPools[remote] = true
				m.addRanges(remote)
			}
		}
		if e.Kind == "secret" && e.Service != "l2tp" && BlockedSecret(e) {
			m.secrets[e.Name] = true
		}
	}
	for _, e := range catalog {
		if e.Kind == "pool" && (hasBloqName(e.Name) || blockedPools[strings.TrimSpace(e.Name)]) {
			m.addRanges(e.Ranges)
		}
	}
	return m
}

func (m *blockedMatcher) addRanges(raw string) {
	for _, token := range strings.Split(raw, ",") {
		part := strings.TrimSpace(token)
		if part == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(part); err == nil {
			m.prefixes = append(m.prefixes, prefix)
			continue
		}
		if startText, endText, ok := strings.Cut(part, "-"); ok {
			start, sErr := netip.ParseAddr(strings.TrimSpace(startText))
			end, eErr := netip.ParseAddr(strings.TrimSpace(endText))
			if sErr == nil && eErr == nil && start.BitLen() == end.BitLen() && start.Compare(end) <= 0 {
				m.ranges = append(m.ranges, blockedIPRange{start: start.Unmap(), end: end.Unmap()})
			}
			continue
		}
		if addr, err := netip.ParseAddr(part); err == nil {
			u := addr.Unmap()
			m.ranges = append(m.ranges, blockedIPRange{start: u, end: u})
		}
	}
}

func (m *blockedMatcher) containsAddress(raw string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, prefix := range m.prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	for _, r := range m.ranges {
		if addr.Compare(r.start) >= 0 && addr.Compare(r.end) <= 0 {
			return true
		}
	}
	return false
}
