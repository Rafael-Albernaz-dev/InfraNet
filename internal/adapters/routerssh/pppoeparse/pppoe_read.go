package pppoeparse

import (
	"bufio"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"strconv"
	"strings"
)

// BuildPPBandCommand generates the bounded RouterOS monitor command from service rows.
func BuildPPBandCommand(rows []equipment.PPRow) (string, bool) {
	if len(rows) > equipment.PPPageTrafficRows {
		return "", false
	}
	selection, ok := buildPPBandSelection(rows)
	if !ok {
		return "", false
	}
	find := `[/interface pppoe-server find where running=yes]`
	if selection != "" {
		find = `[/interface pppoe-server find where running=yes and (` + selection + `)]`
	}
	s := routeros.EscapeScript +
		`; :local up [/system resource get uptime]; :local cpu "?"; ` +
		`:do {:set cpu [/system resource get cpu-load]} on-error={}; ` +
		`:put ("B\t1\t".[/system resource get version]."\t".$up."\t".$cpu); :local ids ` +
		find +
		`; :local n 0; :local bytes 0; :local reason "complete"; ` +
		`:if ([:len $ids]>2048) do={:set reason "rows"} else={` +
		`:foreach i in=$ids do={:if ($reason="complete") do={:do {`
	s += `:local m [/interface pppoe-server monitor $i once as-value]; ` +
		`:local ppBandName [/interface pppoe-server get $i name]; :local rx "?"; :local tx "?"; ` +
		`:local ifs [/interface find where name=$ppBandName and type="pppoe-in"]; ` +
		`:if ([:len $ifs]=1) do={:local p [:pick $ifs 0]; ` +
		`:do {:set rx [/interface get $p rx-byte]; :set tx [/interface get $p tx-byte]} ` +
		`on-error={:set rx "?"; :set tx "?"}}; ` +
		`:local after [/interface pppoe-server monitor $i once as-value]; ` +
		`:if ((($after->"user")!=($m->"user"))||(($after->"caller-id")!=($m->"caller-id"))||` +
		`(($after->"remote-address")!=($m->"remote-address"))||(($after->"uptime")<($m->"uptime"))) ` +
		`do={:set rx "?"; :set tx "?"}; `
	fields := []string{
		`$i`, `$ppBandName`, `($m->"user")`, `($m->"caller-id")`,
		`($m->"remote-address")`, `($m->"uptime")`, `$rx`, `$tx`,
	}
	expr := `"T"`
	for _, field := range fields {
		expr += `."\t".[$esc ` + field + `]`
	}
	s += routeros.Emit(expr) + `} on-error={}}}}; ` + routeros.Footer()
	return s, true
}

func buildPPBandSelection(rows []equipment.PPRow) (string, bool) {
	selection := ""
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Login == "" || len(row.Login) > 256 {
			return "", false
		}
		if !seen[row.Login] {
			if selection != "" {
				selection += " or "
			}
			selection += "user=" + routeros.Literal(row.Login)
			seen[row.Login] = true
		}
	}
	return selection, true
}

// BuildPPFastBandCommand reads PPPoE sessions and pppoe-in counters in two linear scans without monitor.
func BuildPPFastBandCommand(rows []equipment.PPRow) (string, bool) {
	if !validPPBandRows(rows) {
		return "", false
	}
	ifaceFind := `[/interface find where type="pppoe-in"]`
	activeFind := `[/ppp active print as-value where service=pppoe]`
	if len(rows) > 0 && len(rows) <= 50 {
		ifaceSel, activeSel := buildFastBandSelections(rows)
		ifaceFind = `[/interface find where type="pppoe-in" and (` + ifaceSel + `)]`
		activeFind = `[/ppp active print as-value where service=pppoe and (` + activeSel + `)]`
	}
	return buildFastBandBody(ifaceFind, activeFind), true
}

func validPPBandRows(rows []equipment.PPRow) bool {
	if len(rows) > equipment.PPPageTrafficRows {
		return false
	}
	for _, row := range rows {
		if row.Login == "" || len(row.Login) > 256 {
			return false
		}
	}
	return true
}

func buildFastBandSelections(rows []equipment.PPRow) (string, string) {
	var ifaceSel, activeSel strings.Builder
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.Login] {
			continue
		}
		seen[row.Login] = true
		if ifaceSel.Len() > 0 {
			ifaceSel.WriteString(" or ")
			activeSel.WriteString(" or ")
		}
		ifaceSel.WriteString("name=" + routeros.Literal("<pppoe-"+row.Login+">"))
		activeSel.WriteString("name=" + routeros.Literal(row.Login))
	}
	return ifaceSel.String(), activeSel.String()
}

func buildFastBandBody(ifaceFind, activeFind string) string {
	return routeros.EscapeScript +
		`; :local up [/system resource get uptime]; :local cpu "?"; ` +
		`:do {:set cpu [/system resource get cpu-load]} on-error={}; ` +
		`:put ("B\t1\t".[/system resource get version]."\t".$up."\t".$cpu); ` +
		`:local ifs ` + ifaceFind + `; :local act ` + activeFind + `; ` +
		`:local n 0; :local bytes 0; :local reason "complete"; ` +
		`:if (([:len $ifs]>2048)||([:len $act]>2048)) do={:set reason "rows"} else={` +
		`:foreach i in=$ifs do={:if ($reason="complete") do={:do {` +
		`:local line ("C\t".[$esc [/interface get $i name]]."\t".[/interface get $i rx-byte]."\t".[/interface get $i tx-byte]); ` +
		`:if (($bytes+[:len $line]+2)>458752) do={:set reason "wire_bytes"} else={:put $line; :set bytes ($bytes+[:len $line]+2)}` +
		`} on-error={}}}; ` +
		`:foreach r in=$act do={:if ($reason="complete") do={:do {` +
		`:local id [:tostr ($r->".id")]; :local u [:tostr ($r->"uptime")]; ` +
		`:if (([:len $id]>0)&&([:len $u]>0)) do={` +
		`:local line ("S\t".[$esc $id]."\t".[$esc ($r->"name")]."\t".[$esc ($r->"caller-id")]."\t".` +
		`[$esc ($r->"address")]."\t".$u); ` +
		`:if (($bytes+[:len $line]+2)>458752) do={:set reason "wire_bytes"} else={` +
		`:put $line; :set bytes ($bytes+[:len $line]+2); :set n ($n+1)}}` +
		`} on-error={}}}}; ` +
		`:if ([/system resource get uptime]<$up) do={:set reason "reboot"}; ` +
		`:put ("Z\t".$n."\t".$reason."\t".[/system resource get uptime])`
}

func ParsePPBand(text string) ([]equipment.PPTunnel, string, equipment.Code) {
	if len(text) > equipment.PPWireBytes {
		return nil, "", equipment.Limit
	}
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 4096), 8192)
	st := &ppBandParseState{
		seen:     map[string]bool{},
		counters: map[string]ppBandCounter{},
		out:      []equipment.PPTunnel{},
	}
	for scanner.Scan() {
		f := strings.Split(strings.TrimSuffix(scanner.Text(), "\r"), "\t")
		if code := st.consumeLine(f); code != equipment.OK {
			return nil, st.version, code
		}
	}
	if scanner.Err() != nil || !st.ended {
		return nil, st.version, equipment.Partial
	}
	return st.out, st.version, equipment.OK
}

type ppBandCounter struct {
	rx, tx *uint64
}

type ppBandParseState struct {
	version  string
	up       equipment.PPInterval
	cpu      *uint64
	out      []equipment.PPTunnel
	ended    bool
	seen     map[string]bool
	counters map[string]ppBandCounter
}

func (st *ppBandParseState) consumeLine(f []string) equipment.Code {
	if st.ended {
		return equipment.Partial
	}
	if st.version == "" {
		return st.parseHeader(f)
	}
	switch f[0] {
	case "Z":
		return st.parseFooter(f)
	case "C":
		return st.parseCounterRow(f)
	case "S":
		return st.parseSessionRow(f)
	default:
		return st.parseTunnelRow(f)
	}
}

func (st *ppBandParseState) parseHeader(f []string) equipment.Code {
	if (len(f) != 4 && len(f) != 5) || f[0] != "B" || f[1] != "1" {
		return equipment.Partial
	}
	if !strings.HasPrefix(f[2], "6.") && !strings.HasPrefix(f[2], "7.") {
		return equipment.Partial
	}
	st.version = f[2]
	if len(st.version) > 128 {
		return equipment.Partial
	}
	// ignored: validate escaping while retaining the original version token
	if _, ok := routeros.Unescape(st.version); !ok {
		return equipment.Partial
	}
	st.up = ParsePPDuration(f[3])
	if len(f) == 5 {
		st.cpu = routeros.Counter(f[4])
		if st.cpu != nil && *st.cpu > 100 {
			st.cpu = nil
		}
	}
	return equipment.OK
}

func (st *ppBandParseState) parseFooter(f []string) equipment.Code {
	if len(f) != 4 {
		return equipment.Partial
	}
	n, e := strconv.Atoi(f[1])
	final := ParsePPDuration(f[3])
	if e != nil || n != len(st.out) || f[2] != "complete" || !st.up.Known || !final.Known || final.Max < st.up.Min {
		return equipment.Partial
	}
	st.ended = true
	return equipment.OK
}

func (st *ppBandParseState) parseCounterRow(f []string) equipment.Code {
	if len(f) != 4 || len(st.counters) >= equipment.PPMaxRows {
		return equipment.Partial
	}
	name, ok := routeros.Unescape(f[1])
	if !ok || name == "" || len(name) > 256 {
		return equipment.Partial
	}
	st.counters[name] = ppBandCounter{
		rx: routeros.Counter(f[2]),
		tx: routeros.Counter(f[3]),
	}
	return equipment.OK
}

func (st *ppBandParseState) parseSessionRow(f []string) equipment.Code {
	if len(f) != 6 || len(st.out) >= equipment.PPMaxRows {
		return equipment.Partial
	}
	for i := 1; i < len(f); i++ {
		v, ok := routeros.Unescape(f[i])
		if !ok || len(v) > 256 {
			return equipment.Partial
		}
		f[i] = v
	}
	if f[1] == "" || st.seen[f[1]] {
		return equipment.Partial
	}
	st.seen[f[1]] = true
	iface := "<pppoe-" + f[2] + ">"
	cnt := st.counters[iface]
	st.out = append(st.out, equipment.PPTunnel{
		ID: f[1], Name: iface, Login: f[2], Caller: f[3], Address: f[4],
		Uptime: ParsePPDuration(f[5]), RouterUptime: st.up, RouterCPU: st.cpu,
		RX: cnt.rx, TX: cnt.tx,
	})
	return equipment.OK
}

func (st *ppBandParseState) parseTunnelRow(f []string) equipment.Code {
	if len(f) != 9 || f[0] != "T" || len(st.out) >= equipment.PPMaxRows {
		return equipment.Partial
	}
	for i := 1; i < len(f); i++ {
		v, ok := routeros.Unescape(f[i])
		if !ok || len(v) > 256 {
			return equipment.Partial
		}
		f[i] = v
	}
	if f[1] == "" || st.seen[f[1]] {
		return equipment.Partial
	}
	st.seen[f[1]] = true
	st.out = append(st.out, equipment.PPTunnel{
		ID: f[1], Name: f[2], Login: f[3], Caller: f[4], Address: f[5],
		Uptime: ParsePPDuration(f[6]), RouterUptime: st.up, RouterCPU: st.cpu,
		RX: routeros.Counter(f[7]), TX: routeros.Counter(f[8]),
	})
	return equipment.OK
}
