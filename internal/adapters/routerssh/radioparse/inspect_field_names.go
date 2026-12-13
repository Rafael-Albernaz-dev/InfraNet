package radioparse

import (
	"slices"
	"strings"
)

// Field names must come from the protocol vocabulary. Free text can imitate a
// key, so accepting arbitrary keys would allow identifiers to escape masking.
var inspectPresenceFields = strings.Fields(inspectInventoryFields + " " + inventoryShapeFields +
	" caller-id session-id session-key remote-address local-address" +
	" ipv6-address ipv6-prefix ipv6-prefix-length remote-ipv6-address local-ipv6-address" +
	" remote-ipv6-prefix delegated-ipv6-prefix delegation-prefix ipv6-pd-prefix ipv6-prefix-pool ipv6-pool" +
	" radius login username radio-name devicename deviceip lanipaddress wlanipaddress" +
	" mac bssid apmac deviceid serial mrru ap-name master-interface essid service-name" +
	" firmwareversion factory-software wlanopmode cpenetmode tx-signal-strength signal" +
	" actual-mtu max-mru last-activity")

func inspectKnownField(key string) bool {
	return slices.Contains(inspectPresenceFields, key)
}
