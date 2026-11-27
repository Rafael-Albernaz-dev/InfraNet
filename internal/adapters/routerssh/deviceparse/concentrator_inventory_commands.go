package deviceparse

import "infradesktop/internal/modules/equipment"

const concAddressList = "/ip firewall address-list print detail without-paging"
const concAddressListV7 = `:foreach row in=[/ip firewall address-list print as-value proplist=list] do={:put ($row->"list")}`

var concInventoryCommands = map[string]string{
	"reboot-log": `/log print detail without-paging where topics~"system" and ` +
		`message~"without proper shutdown|kernel failure|watchdog timer"`,
	"firewall-filter": firewallReadCommand("filter"),
	"firewall-nat":    firewallReadCommand("nat"),
	"firewall-mangle": firewallReadCommand("mangle"),
	"address-lists":   concAddressListV7,
	"address-list":    concAddressList,
	"dhcp-servers":    "/ip dhcp-server print detail without-paging",
	"dhcp-networks":   "/ip dhcp-server network print detail without-paging",
	"dhcp-leases":     "/ip dhcp-server lease print detail without-paging",
	"dhcp6-bindings":  "/ipv6 dhcp-server binding print detail without-paging",
	"bridges":         "/interface bridge print detail without-paging",
	"bridge-ports":    "/interface bridge port print detail without-paging",
	"bridge-vlans":    "/interface bridge vlan print detail without-paging",
	"switch-ports":    "/interface ethernet switch port print detail without-paging",
	"switch-vlans":    "/interface ethernet switch vlan print detail without-paging",
	"switch-hosts":    "/interface ethernet switch host print detail without-paging",
	"resource-pci":    "/system resource pci print detail without-paging",
	"resource-usb":    "/system resource usb print detail without-paging",
	"resource-irq":    "/system resource irq print detail without-paging",
	"resource-cores":  "/system resource cpu print detail without-paging",
	"cpu-profile":     "/tool profile duration=5s",
	"license":         "/system license print",
	"history":         "/system history print detail without-paging proplist=action,by,policy,time",
	"history-v6":      "/system history print without-paging",
	"user-groups":     "/user group print detail without-paging",
	"ssh-keys":        "/user ssh-keys print without-paging",
	"ssh-private":     "/user ssh-keys private print count-only",
	"ethernet":        "/interface ethernet print detail without-paging",
	"sfp":             `/interface ethernet monitor [find where default-name~"^sfp"] once`,
	"poe":             "/interface ethernet poe monitor [find] once",
}

var concInventoryScopes = map[string][]string{
	equipment.ConcCores:          {"resource-cores"},
	equipment.ConcFirewallFilter: {"firewall-filter"},
	equipment.ConcFirewallNAT:    {"firewall-nat"},
	equipment.ConcFirewallMangle: {"firewall-mangle"},
	equipment.ConcDHCP:           {"dhcp-servers", "dhcp-networks", "dhcp-leases", "dhcp6-bindings"},
	equipment.ConcBridge:         {"bridges", "bridge-ports", "bridge-vlans"},
	equipment.ConcSwitch:         {"switch-ports", "switch-vlans", "switch-hosts"},
	equipment.ConcHardware:       {"resource-pci", "resource-usb", "resource-irq"},
	equipment.ConcCPUProfile:     {"cpu-profile"},
	equipment.ConcLicense:        {"license"},
	equipment.ConcHistory:        {"history"},
	equipment.ConcPhysical:       {"ethernet"},
}

// ConcInventoryCommand returns a fixed read used after a capability check.
func ConcInventoryCommand(name string) ConcentratorCommand {
	return ConcentratorCommand{Name: name, Text: concInventoryCommands[name]}
}

func concInventoryScopeCommands(names []string, major string) []ConcentratorCommand {
	commands := make([]ConcentratorCommand, 0, len(names))
	for _, name := range names {
		if name == "history" && major == "v6" {
			name = "history-v6"
		}
		commands = append(commands, ConcInventoryCommand(name))
	}
	return commands
}
