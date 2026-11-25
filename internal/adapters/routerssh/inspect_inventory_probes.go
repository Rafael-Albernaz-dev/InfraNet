package routerssh

// Every diagnostic selects a fixed read. Pool names stay on the router.
var inspectInventoryCommands = map[string]string{
	"system-resource":      "/system resource print",
	"system-health-detail": "/system health print detail without-paging",
	"system-health":        "/system health print",
	"wireless-live":        ":foreach w in=[/interface wireless find] do={ /interface wireless monitor $w once }",
	"ppp-aaa":              "/ppp aaa print",
	"radius-servers": "/radius print detail without-paging " +
		"proplist=address,service,authentication-port,accounting-port,timeout,disabled,comment",
	"radius-counters":   ":foreach i in=[/radius find] do={ /radius monitor $i once }",
	"radius-incoming":   "/radius incoming print",
	"ip-services":       "/ip service print detail without-paging",
	"snmp-settings":     "/snmp print proplist=enabled,contact,location,trap-target,trap-version,trap-generators",
	"mac-telnet":        "/tool mac-server print",
	"mac-winbox":        "/tool mac-server mac-winbox print",
	"neighbor-settings": "/ip neighbor discovery-settings print",
	"bandwidth-server":  "/tool bandwidth-server print",
	"ip-proxy":          "/ip proxy print",
	"ip-socks":          "/ip socks print",
	"ip-upnp":           "/ip upnp print",
	"ip-addresses":      "/ip address print detail without-paging",
	"ip-route-count":    "/ip route print count-only",
	"ip-static-v6":      "/ip route print detail without-paging where static",
	"ip-static-v7":      "/ip route print detail without-paging where static=yes",
	"ip-dns":            "/ip dns print",
	"ipv4-pools":        "/ip pool print detail without-paging",
	"ipv4-pool-counts": ":foreach p in=[/ip pool find] do={" +
		":local n [/ip pool get $p name]; :put (\"pool=\" . $n); /ip pool used print count-only where pool=$n}",
	"ipv6-pools":         "/ipv6 pool print detail without-paging",
	"ipv6-pool-count":    "/ipv6 pool used print count-only",
	"ethernet-ports":     "/interface ethernet print detail without-paging",
	"ethernet-monitor":   "/interface ethernet monitor [find] once",
	"switch-ports":       "/interface ethernet switch port print detail without-paging",
	"switch-host-count":  "/interface ethernet switch host print count-only",
	"bridge-host-count":  "/interface bridge host print count-only where external=yes",
	"resource-cores":     "/system resource cpu print detail without-paging",
	"routerboard":        "/system routerboard print",
	"system-packages":    "/system package print detail without-paging",
	"system-clock":       "/system clock print",
	"ntp-client":         "/system ntp client print",
	"active-users":       "/user active print detail without-paging",
	"users":              "/user print detail without-paging",
	"wireless-ports":     "/interface wireless print detail without-paging",
	"registration-count": "/interface wireless registration-table print count-only",
}

func inspectCommand(name string) (string, bool) {
	if command, ok := inspectInventoryCommands[name]; ok {
		return command, true
	}
	return inspectCommands[name], false
}
