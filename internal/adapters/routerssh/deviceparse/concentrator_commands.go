package deviceparse

import (
	"maps"

	"infradesktop/internal/modules/equipment"
)

const radiusListCommand = "/radius print detail without-paging"

const ConcVersionCommand = ":put [/system resource get version]"

type ConcentratorCommand struct {
	Name string
	Text string
}

// Fixed read-only commands. RADIUS and SNMP are projected into safe rows
// inside this adapter because older routers reject CLI proplist.
var concentratorCommands = map[string]string{
	"aaa":         "/ppp aaa print",
	"radius-list": radiusListCommand,
	"radius-config-list": `:local ids [/radius find]; :put ("server-ids=" . [:tostr $ids]); ` +
		radiusListCommand + `; :if ([:tostr $ids] != [:tostr [/radius find]]) do={:error "inventory-changed"}`,
	"radius-live": `:foreach id in=[/radius find] do={:put ("server-id=" . $id); /radius monitor $id once}`,
	"radius-in":   "/radius incoming print",
	"radius-status": ` :local ids [/radius find]; :if ([:len $ids] > 0) do={:for n from=0 to=([:len $ids]-1) do={` +
		`:put ("server-number=" . $n); /radius monitor ($ids->$n) once}}; ` +
		`:if ([:tostr $ids] != [:tostr [/radius find]]) do={:error "inventory-changed"}`,
	"addresses":     "/ip address print detail without-paging where dynamic=no",
	"route-count":   "/ip route print count-only",
	"routes-v6":     "/ip route print detail without-paging where static",
	"routes-v7":     "/ip route print detail without-paging where static=yes",
	"default-route": "/ip route print detail without-paging where dst-address=0.0.0.0/0",
	"dns":           "/ip dns print",
	"ipv4-pools":    "/ip pool print detail without-paging",
	"ipv4-used": `:foreach p in=[/ip pool find] do={:local n [/ip pool get $p name]; ` +
		`:put ("pool=" . $n); /ip pool used print count-only where pool=$n}`,
	"pool-profiles": ":foreach p in=[/ppp profile find] do={:put ([/ppp profile get $p name] . " +
		"\"\\t\" . [/ppp profile get $p remote-address])}",
	"ipv6-pools":       "/ipv6 pool print detail without-paging",
	"ipv6-used":        "/ipv6 pool used print count-only",
	"ip-services":      "/ip service print detail without-paging",
	"snmp":             "/snmp print",
	"mac-telnet":       "/tool mac-server print",
	"mac-winbox":       "/tool mac-server mac-winbox print",
	"neighbors":        "/ip neighbor discovery-settings print",
	"bandwidth-server": "/tool bandwidth-server print",
	"proxy":            "/ip proxy print",
	"socks":            "/ip socks print",
	"upnp":             "/ip upnp print",
	"resources":        "/system resource print",
	"health-v6":        "/system health print",
	"health-v7":        "/system health print detail without-paging",
	"board":            "/system routerboard print",
	"packages":         "/system package print detail without-paging",
	"clock":            "/system clock print",
	"ntp":              "/system ntp client print",
	"active-users":     "/user active print detail without-paging",
	"users":            "/user print detail without-paging",
}

var concentratorScopes = map[string][]string{
	equipment.ConcRadius:       {"aaa", "radius-list", "radius-status", "radius-in"},
	equipment.ConcRadiusConfig: {"aaa", "radius-config-list", "radius-in"},
	equipment.ConcRadiusLive:   {"radius-live"},
	equipment.ConcAddresses:    {"addresses"},
	equipment.ConcPools:        {"ipv4-pools", "ipv4-used", "pool-profiles", "ipv6-pools", "ipv6-used"},
	equipment.ConcRoutes:       {"route-count", "routes", "default-route"},
	equipment.ConcDNS:          {"dns"},
	equipment.ConcServices:     {"ip-services", "snmp", "mac-telnet", "mac-winbox", "neighbors", "bandwidth-server", "proxy", "socks", "upnp"},
	equipment.ConcResources:    {"resources"},
	equipment.ConcHealth:       {"health"},
	equipment.ConcBoard:        {"resources", "board", "packages"},
	equipment.ConcClock:        {"clock", "ntp"},
	equipment.ConcUsers:        {"users", "user-groups", "ssh-keys", "ssh-private"},
	equipment.ConcUsersLive:    {"active-users"},
}

func ConcInventoryCommands() map[string]string {
	commands := maps.Clone(concentratorCommands)
	maps.Copy(commands, concInventoryCommands)
	commands["version"] = ConcVersionCommand
	return commands
}

func ConcCommandsForScope(scope, major string) []ConcentratorCommand {
	if names, found := concInventoryScopes[scope]; found {
		return concInventoryScopeCommands(names, major)
	}
	names := concentratorScopes[scope]
	commands := make([]ConcentratorCommand, 0, len(names))
	for _, name := range names {
		if name == "health" || name == "routes" {
			name += "-" + major
		}
		if command, found := concInventoryCommands[name]; found {
			commands = append(commands, ConcentratorCommand{Name: name, Text: command})
			continue
		}
		commands = append(commands, ConcentratorCommand{Name: name, Text: concentratorCommands[name]})
	}
	return commands
}
