package terminal

import (
	"strings"

	"infradesktop/internal/modules/equipment"
)

func allowRouterOS(args []string) bool {
	if args[0] == "/ping" {
		return len(args) == 3 && strings.HasPrefix(args[2], "count=") &&
			boundedPing(args[1], strings.TrimPrefix(args[2], "count="))
	}
	for i, verb := range args {
		switch verb {
		case "print":
			return readableRouterOSMenu(args[:i]) && allowPrintOptions(args[i+1:])
		case "monitor":
			return readableRouterOSMenu(args[:i]) && args[0] == "/interface" &&
				len(args) == i+3 && safeWord(args[i+1]) && args[i+2] == string(equipment.RadioOnce)
		}
	}
	return false
}

var sensitiveRouterOSMenus = []string{
	"/ppp secret", "/user", "/certificate", "/system script", "/system scheduler",
	"/snmp community", "/radius", "/ip ipsec", "/interface wireless security-profiles",
	"/interface wifi security",
}

func readableRouterOSMenu(path []string) bool {
	if len(path) == 0 || !strings.HasPrefix(path[0], "/") {
		return false
	}
	for i, word := range path {
		if i == 0 {
			word = strings.TrimPrefix(word, "/")
		}
		if !safeWord(word) || word != strings.ToLower(word) {
			return false
		}
	}
	for _, sensitive := range sensitiveRouterOSMenus {
		if matchesSensitiveMenu(path, strings.Fields(sensitive)) {
			return false
		}
	}
	return true
}

func matchesSensitiveMenu(path, sensitive []string) bool {
	if len(path) < len(sensitive) {
		return false
	}
	// RouterOS allows abbreviations at each path segment.
	for i, word := range sensitive {
		if !strings.HasPrefix(word, strings.ToLower(path[i])) {
			return false
		}
	}
	return true
}

func allowPrintOptions(options []string) bool {
	for j, arg := range options {
		switch arg {
		case "detail", "stats", "without-paging", "terse", "brief", "count-only", "as-value":
		case "where":
			return j+2 == len(options) && safeFilter(options[j+1])
		default:
			return false
		}
	}
	return true
}

func safeFilter(text string) bool {
	key, value, ok := strings.Cut(text, "=")
	return ok && safeWord(key) && safeText(value, "_.:/%-") && key != "file" && key != "follow"
}
