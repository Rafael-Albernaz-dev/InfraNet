package terminal

import (
	"net/netip"
	"strconv"
	"strings"
)

type Dialect uint8

const (
	RouterOS Dialect = iota + 1
	Shell
)

const MaxCommandBytes = 1024

const (
	RouterOSChangeCount  = `/log print count-only where message~"changed by"`
	RouterOSHistoryCount = "/system history print count-only"
)

func AgentAllowed(dialect Dialect, line string) bool {
	if dialect == RouterOS && line == RouterOSChangeCount {
		return true
	}
	if len(line) > MaxCommandBytes || !safeText(line, " ._:/=|%-") {
		return false
	}
	args := strings.Fields(line)
	if len(args) == 0 {
		return false
	}
	switch dialect {
	case RouterOS:
		return allowRouterOS(args)
	case Shell:
		return allowShell(args)
	}
	return false
}

// Accept the common subset of the two parsers without quoting, expansion,
// escapes, or control bytes. Argument grammar is checked separately.
func safeText(text, extra string) bool {
	return text != "" && strings.IndexFunc(text, func(r rune) bool {
		return !asciiAlphaNumeric(r) && !strings.ContainsRune(extra, r)
	}) == -1
}

func asciiAlphaNumeric(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
}

func safeWord(text string) bool {
	return text != "" && text[0] != '-' && text[0] != '.' && safeText(text, "_.-")
}

func boundedPing(address, count string) bool {
	ip, err := netip.ParseAddr(address)
	if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() || address == "255.255.255.255" {
		return false
	}
	n, err := strconv.Atoi(count)
	return err == nil && n >= 1 && n <= 10 && strconv.Itoa(n) == count
}

func allowShell(args []string) bool {
	switch args[0] {
	case "uptime", "mca-status", "wstalist":
		return len(args) == 1
	case "ifconfig":
		return len(args) == 1 || len(args) == 2 && safeWord(args[1])
	case "iwconfig":
		return allowIWConfig(args[1:])
	case "cat":
		return len(args) == 2 && safeProcPath(args[1])
	case "ping":
		return len(args) == 4 && args[1] == "-c" && boundedPing(args[3], args[2])
	}
	return false
}

func safeProcPath(path string) bool {
	switch path {
	case "/proc/meminfo", "/proc/uptime", "/proc/loadavg":
		return true
	}
	return false
}

func allowIWConfig(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if !safeWord(args[0]) {
		return false
	}
	return len(args) == 1 || len(args) == 5 && args[1] == "|" && args[2] == "grep" && args[3] == "-i" && safeWord(args[4])
}
