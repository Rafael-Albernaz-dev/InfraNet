package pppoe

import (
	"strings"
	"time"
)

const UnknownDisconnectReason = "Não informado nesta leitura"

func SessionKey(row PPRow) string {
	if row.RemoteID == "" {
		return "row:" + row.ID
	}
	return row.RemoteID + "\x00" + row.SessionID + "\x00" + row.Login
}

func ConnectedAt(row PPRow, at time.Time) string {
	if row.Uptime.Known {
		return PPTime(at.Add(-time.Duration(row.Uptime.Min)))
	}
	return PPTime(at)
}

// AverageSessions associates unambiguous interface counters once per cycle.
func AverageSessions(rows []PPRow, previous, current []PPTunnel) {
	before, by := IndexPPPInterfaceCounters(previous, nil), IndexPPPInterfaceCounters(current, nil)
	counts := CountOnlinePPPLogins(rows)
	for i := range rows {
		r := &rows[i]
		r.Download, r.Upload = nil, nil
		if r.State == "OFFLINE" || counts[r.Login] != 1 {
			continue
		}
		now, ok := by[r.Login]
		old, had := before[r.Login]
		if ok && r.Context == nil {
			r.Context = &PPContext{Association: "associated"}
		}
		if ok {
			r.MTU = now.MTU
		}
		if !ok || !had {
			continue
		}
		r.Download, r.Upload = PPBandwidth(old, now)
	}
}

// IndexPPPInterfaceCounters accepts a router-reported alias or the legacy
// canonical dynamic name. An ambiguous login is excluded from the index.
func IndexPPPInterfaceCounters(tunnels []PPTunnel, online map[string]int) map[string]PPTunnel {
	index := make(map[string]PPTunnel, len(tunnels))
	seen := make(map[string]bool, len(tunnels))
	for _, tunnel := range tunnels {
		login := counterLogin(tunnel, online)
		if login == "" {
			continue
		}
		if seen[login] {
			delete(index, login)
			continue
		}
		seen[login] = true
		index[login] = tunnel
	}
	return index
}

// Numbered names are resolved only with the complete set of online logins.
// The same name can be canonical for one login and numbered for another.
func counterLogin(tunnel PPTunnel, online map[string]int) string {
	if tunnel.Login != "" {
		return tunnel.Login
	}
	body, prefixed := strings.CutPrefix(tunnel.Name, "<pppoe-")
	login, closed := strings.CutSuffix(body, ">")
	if !prefixed || !closed || login == "" {
		return ""
	}
	if online == nil {
		return login
	}
	numbered := numberedPPPLogin(login)
	if online[numbered] == 0 {
		return login
	}
	if online[login] != 0 {
		return ""
	}
	return numbered
}

func numberedPPPLogin(login string) string {
	i := strings.LastIndexAny(login, "-_")
	if i <= 0 || i == len(login)-1 || strings.Trim(login[i+1:], "0123456789") != "" {
		return ""
	}
	return login[:i]
}

func CountOnlinePPPLogins(rows []PPRow) map[string]int {
	counts := make(map[string]int, len(rows))
	for _, row := range rows {
		if row.State != "OFFLINE" && row.Login != "" {
			counts[row.Login]++
		}
	}
	return counts
}
