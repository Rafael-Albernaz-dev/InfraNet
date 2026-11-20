package pppoe

import "strings"

const (
	logDisconnectPrefix = "<pppoe-"
	logDisconnectMid    = ">:"
	logTerminating      = "terminating..."
	logPeerNoResponse   = "A CPE parou de responder"
	logPeerDisconnected = "A CPE encerrou a conexão"
	logConcDropped      = "Derrubada pelo concentrador"
	logRouterReasonPfx  = "Motivo do roteador: "
)

// LogDisconnect parses a RouterOS PPPoE termination log line and translates the
// disconnect reason to the user-facing text defined in the screen contract.
func LogDisconnect(msg string) (string, string, bool) {
	s := strings.TrimSpace(msg)
	if !strings.HasPrefix(s, logDisconnectPrefix) {
		return "", "", false
	}
	rest := s[len(logDisconnectPrefix):]
	end := strings.Index(rest, logDisconnectMid)
	if end <= 0 {
		return "", "", false
	}
	login := rest[:end]
	tail := strings.TrimSpace(rest[end+len(logDisconnectMid):])
	if !strings.HasPrefix(tail, logTerminating) {
		return "", "", false
	}
	suffix := tail[len(logTerminating):]
	if suffix == "" {
		return login, logConcDropped, true
	}
	if !strings.HasPrefix(suffix, " - ") {
		return "", "", false
	}
	detail := strings.TrimSpace(strings.TrimPrefix(suffix, " - "))
	switch detail {
	case "":
		return login, logConcDropped, true
	case "peer is not responding":
		return login, logPeerNoResponse, true
	case "disconnected":
		return login, logPeerDisconnected, true
	default:
		return login, logRouterReasonPfx + detail, true
	}
}

// LogPortLink parses RouterOS interface link up/down log messages.
func LogPortLink(msg string) (string, bool, string, bool) {
	s := strings.TrimSpace(msg)
	idx := strings.Index(s, " link ")
	if idx <= 0 {
		return "", false, "", false
	}
	iface := s[:idx]
	if strings.ContainsAny(iface, " \t") {
		return "", false, "", false
	}
	rest := s[idx+len(" link "):]
	if rest == "down" {
		return iface, false, "", true
	}
	if rest == "up" {
		return iface, true, "", true
	}
	if !strings.HasPrefix(rest, "up (") || !strings.HasSuffix(rest, ")") {
		return "", false, "", false
	}
	speed := parseLinkSpeed(rest[len("up (") : len(rest)-1])
	return iface, true, speed, true
}

func parseLinkSpeed(inside string) string {
	parts := strings.Split(inside, ",")
	rate := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[0]), "speed "))
	duplex := ""
	if len(parts) >= 2 {
		duplex = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(parts[1]), " duplex"))
	}
	if rate == "" {
		return duplex
	}
	if duplex == "" {
		return rate
	}
	return rate + " " + duplex
}
