package devicelog

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

const (
	CatPPP       = "ppp"
	CatInterface = "interface"
	CatWireless  = "wireless"
	CatSystem    = "system"
	CatAccess    = "access"
	CatConfig    = "config"
	CatScript    = "script"
	CatDHCP      = "dhcp"
	CatRouting   = "routing"

	SevInfo    = "info"
	SevWarning = "warning"
	SevError   = "error"

	EventPPPSession      = "PPP_SESSION"
	EventPort            = "PORT"
	EventVPNDown         = "VPN_DOWN"
	EventLoginFailure    = "LOGIN_FAILURE"
	EventDeviceAccess    = "DEVICE_ACCESS"
	EventConfigChange    = "CONFIG_CHANGE"
	EventRADIUSFallback  = "RADIUS_FALLBACK"
	EventScriptError     = "SCRIPT_ERROR"
	EventPortCollision   = "PORT_COLLISION"
	EventRadioClientDrop = "WIRELESS_DROP"
	EventPowerReboot     = "POWER_REBOOT"
)

type Class struct {
	Category string
	Severity string
	Event    string
	Subject  string
}

// Classify maps RouterOS log topics and message into UI category, severity, and event metadata.
func Classify(topics, message string) Class {
	tset := splitTopics(topics)
	msg := strings.TrimSpace(message)
	if host, action, ok := parseRADIUSFallback(msg); ok {
		sev := classifySeverity(tset)
		if action == "ligou" {
			sev = SevWarning
		}
		return Class{
			Category: CatConfig,
			Severity: sev,
			Event:    EventRADIUSFallback,
			Subject:  host,
		}
	}
	event, subject := classifyEvent(tset, msg)
	return Class{
		Category: classifyCategory(tset, event),
		Severity: classifySeverity(tset),
		Event:    event,
		Subject:  subject,
	}
}

func splitTopics(topics string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(topics, ",") {
		if tok := strings.ToLower(strings.TrimSpace(part)); tok != "" {
			out[tok] = true
		}
	}
	return out
}

func hasAnyTopic(tset map[string]bool, names ...string) bool {
	for _, n := range names {
		if tset[n] {
			return true
		}
	}
	return false
}

func classifySeverity(tset map[string]bool) string {
	if hasAnyTopic(tset, "error", "critical") {
		return SevError
	}
	if tset["warning"] {
		return SevWarning
	}
	return SevInfo
}

func classifyCategory(tset map[string]bool, event string) string {
	if event == EventLoginFailure || event == EventDeviceAccess {
		return CatAccess
	}
	if event == EventConfigChange || event == EventRADIUSFallback {
		return CatConfig
	}
	switch {
	case hasAnyTopic(tset, "ppp", "pppoe", "l2tp", "pptp", "sstp", "ovpn"):
		return CatPPP
	case tset["interface"]:
		return CatInterface
	case hasAnyTopic(tset, "wireless", "caps", "wifi"):
		return CatWireless
	case tset["dhcp"]:
		return CatDHCP
	case hasAnyTopic(tset, "route", "ospf", "bgp"):
		return CatRouting
	case tset["script"]:
		return CatScript
	case tset["account"]:
		return CatAccess
	default:
		return CatSystem
	}
}

func classifyEvent(tset map[string]bool, msg string) (string, string) {
	if subject, ok := parseLoginFailure(msg); ok {
		return EventLoginFailure, subject
	}
	if subject, ok := parseDeviceAccess(msg); ok {
		return EventDeviceAccess, subject
	}
	// ignored: Only the config actor is needed during classification.
	if subject, _, ok := parseConfigChange(msg); ok {
		return EventConfigChange, subject
	}
	if strings.Contains(msg, "script error:") {
		return EventScriptError, ""
	}
	if strings.Contains(msg, "rebooted without proper shutdown") {
		return EventPowerReboot, ""
	}
	if subject, ok := parsePortCollision(msg); ok {
		return EventPortCollision, subject
	}
	if subject, ok := parseWirelessDrop(tset, msg); ok {
		return EventRadioClientDrop, subject
	}
	return classifySessionOrPort(tset, msg)
}

func classifySessionOrPort(tset map[string]bool, msg string) (string, string) {
	if login, ok := parsePPPoETerminating(msg); ok {
		return EventPPPSession, login
	}
	if hasAnyTopic(tset, "ppp", "pppoe", "l2tp", "pptp", "sstp", "ovpn") {
		if subject, ok := parseVPNTerminating(msg); ok {
			return EventVPNDown, subject
		}
	}
	if iface, ok := parsePortLink(msg); ok {
		return EventPort, iface
	}
	return "", ""
}

func parseRADIUSFallback(msg string) (string, string, bool) {
	// ignored: Only the actor is needed to detect netwatch RADIUS fallback.
	actor, _, ok := parseConfigChange(msg)
	if !ok || !strings.HasPrefix(actor, "netwatch:") {
		return "", "", false
	}
	action := parseRADIUSFallbackEchoAction(msg)
	if action == "" {
		return "", "", false
	}
	host := extractNetwatchHost(actor)
	if host == "" {
		return "", "", false
	}
	return host, action, true
}

func parseRADIUSFallbackEchoAction(msg string) string {
	// ignored: Only the command echo after "(" is inspected.
	_, echo, ok := strings.Cut(msg, "(")
	if !ok || !strings.Contains(echo, "/ppp secret set ") {
		return ""
	}
	if strings.Contains(echo, " disabled=no)") || strings.Contains(echo, " disabled=no ") {
		return "ligou"
	}
	if strings.Contains(echo, " disabled=yes)") || strings.Contains(echo, " disabled=yes ") {
		return "desligou"
	}
	return ""
}

func extractNetwatchHost(actor string) string {
	// ignored: Prefix before "host:" is not part of the netwatch host address.
	if _, afterHost, ok := strings.Cut(actor, "host:"); ok {
		host := strings.TrimSpace(afterHost)
		// ignored: Any trailing netwatch fields after comma are discarded.
		if beforeComma, _, hasComma := strings.Cut(host, ","); hasComma {
			host = strings.TrimSpace(beforeComma)
		}
		if fields := strings.Fields(host); len(fields) > 0 {
			return fields[0]
		}
	}
	return strings.TrimSpace(strings.TrimPrefix(actor, "netwatch:"))
}

func parseLoginFailure(msg string) (string, bool) {
	const prefix = "login failure for user "
	if !strings.HasPrefix(msg, prefix) {
		return "", false
	}
	rest := msg[len(prefix):]
	user, afterFrom, ok := strings.Cut(rest, " from ")
	if !ok || strings.TrimSpace(user) == "" {
		return "", false
	}
	// ignored: The source IP before " via " is not part of the subject.
	_, via, ok := strings.Cut(afterFrom, " via ")
	if !ok || strings.TrimSpace(via) == "" {
		return "", false
	}
	return strings.TrimSpace(user) + " via " + strings.TrimSpace(via), true
}

// ParseDeviceAccessLine parses RouterOS login/logout lines ("user <u> logged in/out [from <ip>] [via ...]").
func ParseDeviceAccessLine(msg string) (user, ip string, loggedOut, ok bool) {
	trimmed := strings.TrimSpace(msg)
	if !strings.HasPrefix(trimmed, "user ") {
		return "", "", false, false
	}
	rest := trimmed[len("user "):]
	var tail string
	if u, afterIn, found := strings.Cut(rest, " logged in"); found {
		user, tail, ok = u, afterIn, true
	} else if u, afterOut, found := strings.Cut(rest, " logged out"); found {
		user, tail, loggedOut, ok = u, afterOut, true, true
	}
	user = strings.TrimSpace(user)
	if !ok || user == "" || strings.ContainsAny(user, " \t") || (tail != "" && !strings.HasPrefix(tail, " ")) {
		return "", "", false, false
	}
	if idx := strings.Index(tail, " from "); idx >= 0 {
		if fields := strings.Fields(tail[idx+len(" from "):]); len(fields) > 0 {
			if addr, err := netip.ParseAddr(fields[0]); err == nil {
				ip = addr.Unmap().String()
			} else {
				ip = fields[0]
			}
		}
	}
	return user, ip, loggedOut, true
}

// IsOwnDeviceAccess reports whether a RouterOS access line belongs to the app's credential
// for that equipment (matching the collector or local host IP when the line provides one).
func IsOwnDeviceAccess(msg, credUser string, ownIPs map[string]bool) bool {
	if credUser == "" {
		return false
	}
	user, ip, _, ok := ParseDeviceAccessLine(msg) // ignored: own access covers both login and logout lines
	if !ok || user != credUser {
		return false
	}
	if ip == "" {
		return true
	}
	return ownIPs[ip]
}

func parseDeviceAccess(msg string) (string, bool) {
	// ignored: Only login lines become EventDeviceAccess; logouts are parsed for display filtering only.
	user, _, loggedOut, ok := ParseDeviceAccessLine(msg)
	if !ok || loggedOut {
		return "", false
	}
	return user, true
}

func parseConfigChange(msg string) (string, string, bool) {
	for _, action := range []string{"added", "removed", "changed"} {
		marker := " " + action + " by "
		// ignored: Only the actor suffix after " by " is needed.
		if _, after, ok := strings.Cut(msg, marker); ok {
			actor := cleanConfigActor(after)
			if actor != "" {
				return actor, action, true
			}
		}
	}
	return "", "", false
}

func cleanConfigActor(raw string) string {
	s := strings.TrimSpace(raw)
	// ignored: Trailing parenthesized command text is stripped.
	if before, _, ok := strings.Cut(s, " ("); ok {
		s = before
	}
	// ignored: Trailing action identifier is stripped.
	if before, _, ok := strings.Cut(s, "/action:"); ok {
		s = before
	}
	return strings.TrimSpace(s)
}

func parsePortCollision(msg string) (string, bool) {
	if !strings.Contains(msg, "excessive or late collision") {
		return "", false
	}
	fields := strings.Fields(msg)
	if len(fields) == 0 {
		return "", false
	}
	return fields[0], true
}

func parseWirelessDrop(tset map[string]bool, msg string) (string, bool) {
	if !hasAnyTopic(tset, "wireless", "caps", "wifi") || !strings.Contains(msg, "disconnected, ") {
		return "", false
	}
	// ignored: Only the prefix before "disconnected, " is needed to extract the MAC.
	head, _, _ := strings.Cut(msg, "disconnected, ")
	// ignored: Only the MAC before "@" is needed.
	if mac, _, ok := strings.Cut(head, "@"); ok {
		return strings.TrimSpace(mac), true
	}
	// ignored: Only the MAC before ":" is needed.
	mac, _, _ := strings.Cut(head, ":")
	return strings.TrimSpace(mac), true
}

// PPPLoginMessages identifies the RouterOS log messages that give a PPPoE connection a start.
func PPPLoginMessages(login string) (authenticated, connected string) {
	prefix := "<pppoe-" + login + ">: "
	return prefix + "authenticated", prefix + "connected"
}

func parsePPPoETerminating(msg string) (string, bool) {
	if !strings.HasPrefix(msg, "<pppoe-") {
		return "", false
	}
	rest := msg[len("<pppoe-"):]
	login, tail, ok := strings.Cut(rest, ">:")
	if !ok || login == "" {
		return "", false
	}
	if !strings.HasPrefix(strings.TrimSpace(tail), "terminating") {
		return "", false
	}
	return login, true
}

func parseVPNTerminating(msg string) (string, bool) {
	// ignored: Only the interface name before ": terminating" is needed.
	subject, _, ok := strings.Cut(msg, ": terminating")
	if !ok {
		return "", false
	}
	subject = strings.TrimSpace(subject)
	if subject == "" || strings.HasPrefix(subject, "<pppoe-") {
		return "", false
	}
	return subject, true
}

func parsePortLink(msg string) (string, bool) {
	iface, rest, ok := strings.Cut(msg, " link ")
	if !ok || iface == "" || strings.ContainsAny(iface, " \t") {
		return "", false
	}
	if rest == "down" || rest == "up" || (strings.HasPrefix(rest, "up (") && strings.HasSuffix(rest, ")")) {
		return iface, true
	}
	return "", false
}

// ConfigAction returns "added", "removed", or "changed" for a configuration log message.
func ConfigAction(message string) string {
	// ignored: Only the action keyword is needed here.
	_, action, _ := parseConfigChange(strings.TrimSpace(message))
	return action
}

// AccumulateConfigCounts increments the added/removed/changed tally stored in after_value.
func AccumulateConfigCounts(existing, action string) string {
	var added, removed, changed int
	for _, field := range strings.Fields(existing) {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			continue
		}
		switch k {
		case "added":
			added = n
		case "removed":
			removed = n
		case "changed":
			changed = n
		}
	}
	switch action {
	case "added":
		added++
	case "removed":
		removed++
	case "changed":
		changed++
	}
	return fmt.Sprintf("added=%d removed=%d changed=%d", added, removed, changed)
}

// RADIUSFallbackAction returns "ligou" (disabled=no) or "desligou" (disabled=yes) for a RADIUS fallback message.
func RADIUSFallbackAction(message string) string {
	// ignored: Only the fallback action keyword is needed here.
	_, action, _ := parseRADIUSFallback(strings.TrimSpace(message))
	return action
}

// AccumulateRADIUSFallbackCounts increments the ligou/desligou tally stored in after_value.
func AccumulateRADIUSFallbackCounts(existing, action string) string {
	var ligou, desligou int
	for _, field := range strings.Fields(existing) {
		k, v, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			continue
		}
		switch k {
		case "ligou":
			ligou = n
		case "desligou":
			desligou = n
		}
	}
	switch action {
	case "ligou":
		ligou++
	case "desligou":
		desligou++
	}
	return fmt.Sprintf("ligou=%d desligou=%d", ligou, desligou)
}

// EventDetail extracts structured before/after metadata for persisted log events.
func EventDetail(event, message string) (string, string) {
	msg := strings.TrimSpace(message)
	switch event {
	case EventDeviceAccess:
		// ignored: Only the suffix after " from " is needed.
		if _, afterFrom, ok := strings.Cut(msg, " from "); ok {
			if ip, via, ok := strings.Cut(afterFrom, " via "); ok {
				return strings.TrimSpace(ip), strings.TrimSpace(via)
			}
		}
	case EventScriptError:
		// ignored: Only the error detail after "script error:" is needed.
		if _, detail, ok := strings.Cut(msg, "script error:"); ok {
			return "", Mask(strings.TrimSpace(detail))
		}
	case EventVPNDown:
		// ignored: Only the reason after "terminating... - " is needed.
		if _, detail, ok := strings.Cut(msg, "terminating... - "); ok {
			return "", Mask(strings.TrimSpace(detail))
		}
		// ignored: Only the reason after "terminating - " is needed.
		if _, detail, ok := strings.Cut(msg, "terminating - "); ok {
			return "", Mask(strings.TrimSpace(detail))
		}
	case EventRadioClientDrop:
		// ignored: Only the disconnect reason after "disconnected, " is needed.
		if _, rest, ok := strings.Cut(msg, "disconnected, "); ok {
			if reason, sig, ok := strings.Cut(rest, ", signal strength "); ok {
				return Mask(strings.TrimSpace(reason)), strings.TrimSpace(sig)
			}
			return Mask(strings.TrimSpace(rest)), ""
		}
	}
	return "", ""
}
