package pppoeparse

import (
	"bufio"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"regexp"
	"strconv"
	"strings"
)

// BuildPPBandCommand generates the bounded RouterOS monitor command from service rows.
func BuildPPBandCommand(rows []equipment.PPRow) (string, bool) {
	if len(rows) > 200 {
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
	ifaceFind := `[/interface find where type="pppoe-in" and running=yes]`
	activeFind := `[/ppp active print as-value where service=pppoe]`
	coverage := "all"
	if len(rows) > 0 && len(rows) <= 50 {
		ifaceSel, activeSel := buildFastBandSelections(rows)
		// Escaped filters for long logins can exceed RouterOS script limits.
		if len(ifaceSel)+len(activeSel) <= 48*1024 {
			coverage = "selected"
			ifaceFind = `[/interface find where type="pppoe-in" and running=yes and (` + ifaceSel + ` or dynamic=no)]`
			activeFind = `[/ppp active print as-value where service=pppoe and (` + activeSel + `)]`
		}
	}
	return buildFastBandBody(ifaceFind, activeFind, coverage), true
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
		numbered := "^<pppoe-" + regexp.QuoteMeta(row.Login) + "[-_][0-9]+>$"
		ifaceSel.WriteString(" or name~" + routeros.Literal(numbered))
		activeSel.WriteString("name=" + routeros.Literal(row.Login))
	}
	return ifaceSel.String(), activeSel.String()
}

func buildFastBandBody(ifaceFind, activeFind, coverage string) string {
	return routeros.EscapeScript +
		`; :local up [/system resource get uptime]; :local cpu "?"; ` +
		`:do {:set cpu [/system resource get cpu-load]} on-error={}; ` +
		`:put ("B\t1\t".[/system resource get version]."\t".$up."\t".$cpu."\t".` + routeros.Literal(coverage) + "); " +
		pppInterfaceAliases + `:local ifs ` + ifaceFind + `; :local act ` + activeFind + `; ` +
		`:local n 0; :local bytes 0; :local reason "complete"; ` +
		`:if (([:len $ifs]>2048)||([:len $act]>2048)) do={:set reason "rows"} else={` +
		`:foreach i in=$ifs do={:if ($reason="complete") do={:do {` +
		readPPPInterfaceAlias +
		`:local line ("C\t".[$esc $ppName]."\t".[/interface get $i rx-byte]."\t".[/interface get $i tx-byte]."\t".[$esc $ppLogin]); ` +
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
		seen:         map[string]bool{},
		counterNames: map[string]bool{},
		out:          []equipment.PPTunnel{},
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
	st.attachCounters()
	return st.out, st.version, equipment.OK
}

type ppBandParseState struct {
	version      string
	up           equipment.PPInterval
	cpu          *uint64
	out          []equipment.PPTunnel
	ended        bool
	seen         map[string]bool
	counters     []equipment.PPTunnel
	counterNames map[string]bool
	sessionRows  []int
	allActive    bool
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
	if (len(f) < 4 || len(f) > 6) || f[0] != "B" || f[1] != "1" {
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
	if len(f) >= 5 {
		st.cpu = routeros.Counter(f[4])
		if st.cpu != nil && *st.cpu > 100 {
			st.cpu = nil
		}
	}
	if len(f) == 6 {
		if f[5] != "all" && f[5] != "selected" {
			return equipment.Partial
		}
		st.allActive = f[5] == "all"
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
	if (len(f) != 4 && len(f) != 5) || len(st.counters) >= equipment.PPMaxRows {
		return equipment.Partial
	}
	name, ok := routeros.Unescape(f[1])
	if !ok || name == "" || len(name) > 256 || st.counterNames[name] {
		return equipment.Partial
	}
	counter := equipment.PPTunnel{Name: name, RX: routeros.Counter(f[2]), TX: routeros.Counter(f[3])}
	if len(f) == 5 {
		login, valid := routeros.Unescape(f[4])
		if !valid || len(login) > 256 {
			return equipment.Partial
		}
		counter.Login = login
	}
	st.counterNames[name] = true
	st.counters = append(st.counters, counter)
	return equipment.OK
}

func (st *ppBandParseState) attachCounters() {
	if len(st.counters) == 0 {
		return
	}
	counts := make(map[string]int, len(st.sessionRows))
	for _, i := range st.sessionRows {
		counts[st.out[i].Login]++
	}
	var complete map[string]int
	if st.allActive {
		complete = counts
	}
	index := pppoe.IndexPPPInterfaceCounters(st.counters, complete)
	for _, i := range st.sessionRows {
		session := &st.out[i]
		counter, found := index[session.Login]
		if found && counts[session.Login] == 1 {
			session.Name, session.RX, session.TX = counter.Name, counter.RX, counter.TX
		}
	}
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
	st.sessionRows = append(st.sessionRows, len(st.out))
	st.out = append(st.out, equipment.PPTunnel{
		ID: f[1], Name: iface, Login: f[2], Caller: f[3], Address: f[4],
		Uptime: ParsePPDuration(f[5]), RouterUptime: st.up, RouterCPU: st.cpu,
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
