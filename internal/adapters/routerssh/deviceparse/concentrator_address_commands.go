package deviceparse

import (
	"fmt"
	"strings"

	"infradesktop/internal/adapters/routerssh/internal/routeros"
)

func ConcAddressSummaryCommand(major string) string {
	query := "/ip firewall address-list print as-value"
	if major == "v7" {
		query += " proplist=list,dynamic,timeout"
	}
	return routeros.EscapeScript + `; :foreach row in=[` + query + `] do={` +
		`:put ([$esc ($row->"list")]."\t".[:tostr ($row->"dynamic")]."\t".[:tostr ($row->"timeout")])}`
}

func ConcAddressDetailsCommand(name string) string {
	// RouterOS string literals interpolate dollar signs. Hex-escape every input byte.
	var encoded strings.Builder
	for i := 0; i < len(name); i++ {
		fmt.Fprintf(&encoded, `\%02X`, name[i])
	}
	return concAddressList + ` where list="` + encoded.String() + `"`
}

const ConcAddressPPPoECommand = routeros.EscapeScript + `; :foreach id in=[/ppp active find where service=pppoe] do={` +
	`:put ([:tostr [/ppp active get $id address]]."\t".[$esc [/ppp active get $id name]])}`
