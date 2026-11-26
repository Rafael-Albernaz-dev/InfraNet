package radioparse

import (
	"regexp"
	"slices"
	"strings"
)

var inspectCount = regexp.MustCompile("^[0-9]{1,12}$")

// Only known field names leave the adapter. A RouterOS comment or error is
// free-form text and can contain credentials or subscriber data.
const inspectInventoryFields = "accept accepts accounting accounting-port active address advertise " +
	"allow-remote-requests allowed-interface-list arp authentication authentication-port " +
	"auto-negotiation available bandwidth brand-name bridge cache-on-disk cache-size " +
	"certificate channel-width clock comment country cpu current-firmware current-limit cycle-index " +
	"date default-name dhcp-support disabled discovery-interfaces discover-interface-list " +
	"distance dns-server dst-address dynamic dynamic-servers enabled expire-time external " +
	"factory-firmware firmware-type flags frequency from full-duplex gateway gateway-status group " +
	"hw hw-offload identity immediate-gw interface invalid ipv6 last-link-down-time last-link-up-time " +
	"last-logged-in last-request-rtt last-started link-downs load local-port max-cache-size max-client-connections " +
	"max-server-connections memory metric model mode mtu name network next-pool noise-floor number " +
	"offset owner pending poll-interval pool port power prefix prefix-length primary-ntp protocol " +
	"query-server-timeout radius-accounting radius-interim-update ranges rate reachable rejects " +
	"requests resends route-tag routing-mark routing-table running rx-flow-control secondary-ntp " +
	"security-profile serial-number servers service sfp-module-present sfp-rx-power sfp-temperature " +
	"sfp-tx-power sfp-vendor-name sfp-vendor-part-number since size status switch synchronized " +
	"time time-zone-autodetect time-zone-name timeout timeouts tx-flow-control type unit " +
	"upgrade-firmware use-doh-server use-radius user value version via vlan-header vlan-mode " +
	"vlan-id vrf wireless-protocol address-list bad-replies bad-reply called-id " +
	"accept-redirects board-name default-vlan-id gmt-offset " +
	"ip-tos link-partner-advertising ntp-server ntp-server-ip ntp-status overall-tx-ccq " +
	"parent-proxy parent-proxy-port registered-clients routerboard rx-rate server-dns-names " +
	"src-address tx-rate update-channel use-ip-firewall verify-doh-cert " +
	"allow-secure-mode architecture-name authentication-types authentication-timeout band build-time " +
	"cpu-count cpu-frequency cpu-load cpu-temperature flash-size free-hdd-space free-memory " +
	"frequency-mode installed-version latest-version link signal-strength ssid total-hdd-space " +
	"total-memory uptime voltage temperature trap-target trap-version trap-generators " +
	"bootloader copyright platform sfp-supply-voltage sfp-tx-bias-current sfp-wavelength " +
	"bad-replies channels current-antenna rx-ccq tx-ccq wmm-support wps-mode"

func AnonymizeInventoryProbe(raw, name string) string {
	count := strings.HasSuffix(name, "-count") || name == "ipv4-pool-counts"
	known := strings.Fields(inspectInventoryFields)
	var safe []string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r", ""), "\n") {
		if name == "users" {
			prefix := inspectRow.FindString(line)
			if strings.HasPrefix(strings.TrimSpace(line[len(prefix):]), ";;;") {
				safe = append(safe, prefix+"comment=[anonimizado]")
				continue
			}
		}
		if row := inspectInventoryLine(line, known, count); row != "" {
			safe = append(safe, row)
		}
	}
	return strings.Join(safe, "\n")
}

func inspectInventoryLine(line string, known []string, count bool) string {
	switch trimmed := strings.TrimSpace(line); {
	case count && inspectCount.MatchString(trimmed):
		return trimmed
	case strings.Contains(line, ";;;"):
		return ""
	}
	if fields := inspectColon.FindStringSubmatch(line); fields != nil {
		if slices.Contains(known, fields[2]) && fields[3] != "" {
			return fields[1] + fields[2] + ": [anonimizado]"
		}
		return ""
	}
	var fields []string
	for _, pair := range inspectAssignments.FindAllStringSubmatch(line, -1) {
		if slices.Contains(known, pair[1]) {
			fields = append(fields, pair[1]+"=[anonimizado]")
		}
	}
	if len(fields) == 0 {
		return ""
	}
	return inspectRow.FindString(line) + strings.Join(fields, " ")
}
