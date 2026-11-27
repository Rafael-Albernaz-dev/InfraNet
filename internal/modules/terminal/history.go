package terminal

import (
	"strings"

	"infradesktop/internal/modules/cfgbackup"
)

func MaskOutput(text string) string {
	return cfgbackup.Mask(text)
}

func HistoryLine(dialect Dialect, line string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || (dialect == RouterOS && !changesRouterOS(line)) {
		return "", false
	}
	return MaskOutput(line), true
}

func changesRouterOS(line string) bool {
	for _, cmd := range strings.Split(line, ";") {
		args := strings.Fields(cmd)
		if len(args) == 0 {
			continue
		}
		if changesRouterOSCommand(args) {
			return true
		}
	}
	return false
}

func changesRouterOSCommand(args []string) bool {
	for _, arg := range args {
		verb := strings.TrimPrefix(strings.ToLower(arg), "/")
		switch verb {
		case "print", "monitor", "ping", "export":
			return false
		case "add", "set", "remove", "enable", "disable", "reset", "reboot",
			"import", "upgrade", "reset-configuration", "run", "install", "move", "unset":
			return true
		}
	}
	return strings.HasPrefix(args[0], "/system")
}
