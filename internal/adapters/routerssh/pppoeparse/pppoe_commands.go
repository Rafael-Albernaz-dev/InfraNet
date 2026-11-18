package pppoeparse

import (
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"strings"
)

// PPPoECommand requests detail because the live meter needs the session-id
// omitted by the default as-value projection on RouterOS 6 and 7.
const PPPoECommand = routeros.EscapeScript + `; :local up [/system resource get uptime]; ` +
	`:local rows [/ppp active print detail as-value where service=pppoe]; ` +
	`:local count [:len $rows]; ` +
	`:put ("H\t1\t".$count."\t".[/system resource get version]."\t".$up); ` +
	`:local n 0; :local bytes 0; :local reason "complete"; ` +
	`:if ($count>2048) do={:set reason "rows"} else={` +
	`:foreach r in=$rows do={:if ($reason="complete") do={:do {` +
	`:local id [:tostr ($r->".id")]; :local u [:tostr ($r->"uptime")]; ` +
	`:if (([:len $id]>0)&&([:len $u]>0)) do={` +
	`:local line ("R\t".[$esc $id]."\t".[$esc ($r->"session-id")]."\t".` +
	`[$esc ($r->"name")]."\t".[$esc ($r->"address")]."\t".` +
	`[$esc ($r->"caller-id")]."\t".$u."\t".[$esc ($r->"encoding")]); ` +
	`:if (($bytes+[:len $line]+2)>458752) do={:set reason "wire_bytes"} else={` +
	`:put $line; :set bytes ($bytes+[:len $line]+2); :set n ($n+1)}}` +
	`} on-error={}}}}; ` +
	`:if ([/system resource get uptime]<$up) do={:set reason "reboot"}; ` +
	`:put ("Z\t".$n."\t".$reason."\t".[/system resource get uptime])`

// PPPoEEscape is shared only with the synthetic peer's serializer; the parser is independent.
func PPPoEEscape(s string) string {
	r := strings.NewReplacer("\\", "\\\\", "\t", "\\t", "\r", "\\r", "\n", "\\n")
	return r.Replace(s)
}
