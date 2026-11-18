package pppoeparse

import (
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"strings"
)

const PDPingContextV6 = `:put ("C\tv6\t".[/ip route vrf print count-only where disabled!=yes and invalid!=yes]."\t".[/ip route rule print count-only where disabled!=yes and invalid!=yes]."\t".[/ip firewall mangle print count-only where chain=output and disabled!=yes and invalid!=yes])`
const PDPingContextV7 = `:put ("C\tv7\t".[/ip vrf print count-only where name!="main" and disabled!=yes and invalid!=yes]."\t".[/routing rule print count-only where disabled!=yes and invalid!=yes]."\t".[/ip firewall mangle print count-only where chain=output and disabled!=yes and invalid!=yes])`

func PingContextSafe(family, text string) bool {
	text, counts, ok := ppCountPrelude(text, 3)
	if !ok {
		return false
	}
	fields := strings.Split(strings.TrimSpace(text), "\t")
	if len(fields) != 5 || fields[0] != "C" || fields[1] != family {
		return false
	}
	for i, value := range fields[2:] {
		n, ok := pdNumber(value, 1000000)
		if !ok || n != 0 || len(counts) != 0 && counts[i] != n {
			return false
		}
	}
	return true
}

func pdRemoteIdentity(value string, remote bool) bool {
	if remote {
		if !strings.HasPrefix(value, "*") || len(value) < 2 || len(value) > 17 {
			return false
		}
		for _, c := range value[1:] {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
		return true
	}
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == ':' || c == '.' || c == '_') {
			return false
		}
	}
	return true
}
func BuildPDPingCommand(target *equipment.PPPingTarget) (string, bool) {
	if target == nil || !routeros.Clean(target.Row.Login, 256) {
		return "", false
	}
	address, ok := equipment.PPPingAddress(target.Row)
	if !ok {
		return "", false
	}
	family := target.Observation.Provenance.Family
	argument, pingCommand := "", "/tool ping"
	switch family {
	case equipment.RouterFamilyV6:
		argument = "routing-table=main"
		// ROS6 /tool ping resolves to ping-speed, not the ICMP command.
		pingCommand = "/ping"
	case equipment.RouterFamilyV7:
		argument = "vrf=main"
	default:
		return "", false
	}
	login := routeros.Literal(target.Row.Login)
	command := `:do {:if ([/ppp active print count-only where name=` + login +
		` and address=` + address + `]!=1) do={:put "E\tsession"} else={` +
		pingCommand + ` address=` + address + ` count=3 interval=200ms size=64 ttl=64 ` +
		argument + `}} on-error={:put "E\tsession"}`

	return command, true
}

// BuildPingWindowCommand keeps the exact session/context guards of the finite
// diagnostic, changing only the ICMP command and its finite packet count.
func BuildPingWindowCommand(target *equipment.PPPingTarget) (string, bool) {
	command, ok := BuildPDPingCommand(target)
	if !ok {
		return "", false
	}
	// Only the final command suffix is rewritten: a login is opaque data and
	// may itself contain these words inside its escaped RouterOS string.
	start := strings.LastIndex(command, "/tool ping address=")
	if start >= 0 {
		command = command[:start] + strings.Replace(command[start:], "/tool ping address=", "/ping address=", 1)
	}
	start = strings.LastIndex(command, " count=3 interval=200ms")
	if start < 0 {
		return "", false
	}
	command = command[:start] + strings.Replace(command[start:], " count=3 interval=200ms", " interval=1s", 1)
	return command, true
}
