package terminal

import (
	"strings"

	"infradesktop/internal/modules/equipment"
)

func allowRouterOS(args []string) bool {
	switch {
	case args[0] == "/ping":
		return len(args) == 3 && strings.HasPrefix(args[2], "count=") &&
			boundedPing(args[1], strings.TrimPrefix(args[2], "count="))
	case len(args) == 5 && strings.Join(args[:3], " ") == "/interface ethernet monitor":
		return safeWord(args[3]) && args[4] == string(equipment.RadioOnce)
	default:
		return allowPrint(args)
	}
}

func allowPrint(args []string) bool {
	for i, arg := range args {
		if arg == "print" {
			return printMenu(strings.Join(args[:i], " ")) && allowPrintOptions(args[i+1:])
		}
	}
	return false
}

func printMenu(menu string) bool {
	switch menu {
	case "/system resource", "/system health", "/system identity", "/system clock",
		"/interface", "/interface ethernet", "/interface vlan", "/interface bridge",
		"/interface bridge port", "/interface wireless", "/interface wireless registration-table",
		"/interface wifi", "/interface wifi registration-table", "/interface pppoe-server server",
		"/ip address", "/ip route", "/ipv6 address", "/ipv6 route",
		"/ip firewall filter", "/ip firewall nat", "/ip firewall address-list",
		"/ip dhcp-server lease", "/ppp active", "/log":
		return true
	}
	return false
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
	return ok && safeWord(key) && safeText(value, "_.:/%-")
}
