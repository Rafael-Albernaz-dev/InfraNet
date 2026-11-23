package pppoeparse

// RouterOS can give running PPPoE interfaces configured or numbered names.
// Keep the router's association when available, without per-session monitor reads.
const pppInterfaceAliases = `:local ppAliases [:toarray ""]; :do {` +
	`:local ppBindings [/interface pppoe-server find where running=yes and (dynamic=no or name~"[-_][0-9]+>")]; ` +
	`:if ([:len $ppBindings]<=2048) do={:foreach ppID in=$ppBindings do={:do {` +
	`:local ppN [/interface pppoe-server get $ppID name]; ` +
	`:if (([:pick $ppN 0 7]!="<pppoe-")||($ppN~"[-_][0-9]+>")) do={` +
	`:local ppU [/interface pppoe-server get $ppID user]; ` +
	`:if (([:len $ppN]>0)&&([:len $ppU]>0)) do={:set ($ppAliases->$ppN) $ppU}}` +
	`} on-error={}}}} on-error={}; `

const readPPPInterfaceAlias = `:local ppName [/interface get $i name]; :local ppLogin ""; ` +
	`:if ([:typeof ($ppAliases->$ppName)]="str") do={:set ppLogin ($ppAliases->$ppName)}; `
