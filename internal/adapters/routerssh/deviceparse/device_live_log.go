package deviceparse

import (
	"bufio"
	"fmt"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	liveLogMaxEntries       = 300
	deviceLogInitialEntries = 100
	liveLogWireLimit        = 64 * 1024
	liveLogFilterB          = `(topics~"pppoe" and message~"terminating") or (topics~"interface" and message~"link (up|down)")`
	deviceLogFilter         = `!(topics~"debug")`
)

// DeviceLogCommand returns a read-only RouterOS script that emits the router clock,
// the newest non-debug entries after the given numeric .id cursor and a footer.
// The first read bounds history more tightly than incremental reads.
func DeviceLogCommand(after uint64) string {
	maxEntries := liveLogMaxEntries
	if after == 0 {
		maxEntries = deviceLogInitialEntries
	}
	return routeros.EscapeScript + `; ` +
		`:local ppAfter ` + strconv.FormatUint(after, 10) + `; ` +
		`:local ppIDs [/log find where ` + deviceLogFilter + `]; ` +
		`:local ppD "?"; :local ppT "?"; :local ppG "?"; ` +
		`:do {:set ppD ("=".[/system clock get date]); ` +
		`:set ppT ("=".[/system clock get time]); ` +
		`:set ppG ("=".[:tonum [/system clock get gmt-offset]])} on-error={}; ` +
		`:put ("C\t".$ppD."\t".$ppT."\t".$ppG); ` +
		`:local ppIdx [:len $ppIDs]; :local ppMax "*0"; :local ppMaxN 0; ` +
		`:local ppEmit 0; :local ppBytes 0; :local ppLim "false"; :local ppDone false; ` +
		`:while (($ppIdx>0)&&(!$ppDone)) do={:set ppIdx ($ppIdx-1); ` +
		`:local ppI ($ppIDs->$ppIdx); :local ppS [:tostr $ppI]; ` +
		`:if ([:pick $ppS 0 1]="*") do={:local ppN [:tonum ("0x".[:pick $ppS 1 [:len $ppS]])]; ` +
		`:if ([:typeof $ppN]="num") do={:if ($ppN>$ppMaxN) do={:set ppMaxN $ppN; :set ppMax $ppS}; ` +
		`:if ($ppN<=$ppAfter) do={:set ppDone true} else={` +
		`:if ($ppEmit>=` + strconv.Itoa(maxEntries) + `) do={:set ppLim "true"; :set ppDone true} else={` +
		`:do {:local ppR [/log get $ppI]; :local ppTp ""; ` +
		`:foreach ppK in=($ppR->"topics") do={:if ([:len $ppTp]>0) do={:set ppTp ($ppTp.",".$ppK)} ` +
		`else={:set ppTp $ppK}}; ` +
		`:local ppLn ("L\t".$ppS."\t=".[$esc ($ppR->"time")]."\t=".[$esc $ppTp].` +
		`"\t=".[$esc ($ppR->"message")]); ` +
		`:if (($ppBytes+[:len $ppLn]+2)<=60000) do={:put $ppLn; ` +
		`:set ppBytes ($ppBytes+[:len $ppLn]+2); :set ppEmit ($ppEmit+1)} ` +
		`else={:set ppLim "true"; :set ppDone true}} on-error={}}}}}}; ` +
		`:put ("Z\t".$ppEmit."\t".$ppMax."\t".$ppLim)`
}

// LogCommand returns a read-only RouterOS script that emits the router clock,
// up to the 300 newest PPPoE disconnect and interface link log entries after
// the given numeric .id cursor, and a bounded summary footer.
func LogCommand(after uint64) string {
	return buildLogCommand(after, liveLogFilterB)
}

func buildLogCommand(after uint64, filter string) string {
	return routeros.EscapeScript + `; ` +
		`:local ppAfter ` + strconv.FormatUint(after, 10) + `; ` +
		`:local ppIDs [/log find where ` + filter + `]; ` +
		`:local ppD "?"; :local ppT "?"; :local ppG "?"; ` +
		`:do {:set ppD ("=".[/system clock get date]); ` +
		`:set ppT ("=".[/system clock get time]); ` +
		`:set ppG ("=".[:tonum [/system clock get gmt-offset]])} on-error={}; ` +
		`:put ("C\t".$ppD."\t".$ppT."\t".$ppG); ` +
		`:local ppTotal 0; :local ppMax "*0"; :local ppMaxN 0; ` +
		`:foreach ppI in=$ppIDs do={:local ppS [:tostr $ppI]; ` +
		`:if ([:pick $ppS 0 1]="*") do={:local ppN [:tonum ("0x".[:pick $ppS 1 [:len $ppS]])]; ` +
		`:if ([:typeof $ppN]="num") do={:if ($ppN>$ppMaxN) do={:set ppMaxN $ppN; :set ppMax $ppS}; ` +
		`:if ($ppN>$ppAfter) do={:set ppTotal ($ppTotal+1)}}}}; ` +
		`:local ppSkip 0; :local ppLim "false"; ` +
		`:if ($ppTotal>` + strconv.Itoa(liveLogMaxEntries) + `) do={:set ppSkip ($ppTotal-` +
		strconv.Itoa(liveLogMaxEntries) + `); :set ppLim "true"}; ` +
		`:local ppSeen 0; :local ppEmit 0; :local ppBytes 0; :local ppStop false; ` +
		`:foreach ppI in=$ppIDs do={:local ppS [:tostr $ppI]; ` +
		`:if ([:pick $ppS 0 1]="*") do={:local ppN [:tonum ("0x".[:pick $ppS 1 [:len $ppS]])]; ` +
		`:if (([:typeof $ppN]="num")&&($ppN>$ppAfter)) do={:set ppSeen ($ppSeen+1); ` +
		`:if ($ppSeen>$ppSkip) do={:do {:local ppTp ""; ` +
		`:foreach ppK in=[/log get $ppI topics] do={:if ([:len $ppTp]>0) do={:set ppTp ($ppTp.",".$ppK)} ` +
		`else={:set ppTp $ppK}}; ` +
		`:local ppLn ("L\t".$ppS."\t=".[$esc [/log get $ppI time]]."\t=".[$esc $ppTp].` +
		`"\t=".[$esc [/log get $ppI message]]); ` +
		`:if ((!$ppStop)&&(($ppBytes+[:len $ppLn]+2)<=60000)) do={:put $ppLn; ` +
		`:set ppBytes ($ppBytes+[:len $ppLn]+2); :set ppEmit ($ppEmit+1)} ` +
		`else={:set ppLim "true"; :set ppStop true}} on-error={}}}}}; ` +
		`:put ("Z\t".$ppEmit."\t".$ppMax."\t".$ppLim)`
}

type liveLogParser struct {
	hasClock bool
	ended    bool
	clock    time.Time
	zone     *time.Location
	lines    []equipment.LogLine
	maxID    uint64
	limited  bool
}

func ParseLiveLog(text string) (equipment.DeviceLog, equipment.Code) {
	parser, code := scanLiveLog(text)
	if code != equipment.OK {
		return equipment.DeviceLog{}, code
	}
	if !parser.ended {
		return equipment.DeviceLog{}, equipment.Partial
	}
	return parser.result(), equipment.OK
}

// ParseLiveLogTruncated recovers only complete records from a timed-out read.
func ParseLiveLogTruncated(text string) (equipment.DeviceLog, equipment.Code) {
	if len(text) > liveLogWireLimit {
		return equipment.DeviceLog{}, equipment.Limit
	}
	var tail string
	if !strings.HasSuffix(text, "\n") {
		end := strings.LastIndexByte(text, '\n') + 1
		text, tail = text[:end], strings.TrimSuffix(text[end:], "\r")
	}
	parser, code := scanLiveLog(text)
	if code != equipment.OK {
		return equipment.DeviceLog{}, code
	}
	if parser.ended {
		if strings.TrimSpace(tail) != "" {
			return equipment.DeviceLog{}, equipment.Partial
		}
		return parser.result(), equipment.OK
	}
	// A complete footer can arrive without its final newline.
	if strings.HasPrefix(tail, "Z\t") && parser.parseFooter(strings.Split(tail, "\t")) == equipment.OK {
		return parser.result(), equipment.OK
	}
	if len(parser.lines) == 0 {
		return equipment.DeviceLog{}, equipment.Partial
	}
	for _, line := range parser.lines {
		parser.maxID = max(parser.maxID, line.ID)
	}
	parser.limited = true
	return parser.result(), equipment.OK
}

func scanLiveLog(text string) (*liveLogParser, equipment.Code) {
	if routeros.CollectorSyntaxDiagnostic(text) {
		return nil, equipment.CollectorDefect
	}
	if len(text) > liveLogWireLimit {
		return nil, equipment.Limit
	}
	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 4096), 8192)
	p := &liveLogParser{lines: []equipment.LogLine{}}
	for scanner.Scan() {
		raw := strings.TrimSuffix(scanner.Text(), "\r")
		if raw == "" {
			continue
		}
		if code := p.consume(strings.Split(raw, "\t")); code != equipment.OK {
			return nil, code
		}
	}
	if scanner.Err() != nil || !p.hasClock {
		return nil, equipment.Partial
	}
	return p, equipment.OK
}

func (p *liveLogParser) result() equipment.DeviceLog {
	return equipment.DeviceLog{Lines: p.lines, MaxID: p.maxID, Limited: p.limited}
}

func (p *liveLogParser) consume(f []string) equipment.Code {
	if p.ended || len(f) == 0 {
		return equipment.Partial
	}
	switch f[0] {
	case "C":
		return p.parseClock(f)
	case "L":
		return p.parseLine(f)
	case "Z":
		return p.parseFooter(f)
	default:
		return equipment.Partial
	}
}

func (p *liveLogParser) parseClock(f []string) equipment.Code {
	if p.hasClock || len(f) != 4 {
		return equipment.Partial
	}
	d, t, o := deviceOptional(f[1]), deviceOptional(f[2]), deviceOptional(f[3])
	if d == nil || t == nil || o == nil {
		return equipment.Partial
	}
	zone, ok := parseRouterZone(*o)
	if !ok {
		return equipment.Partial
	}
	stamp, ok := parseRouterClock(*d, *t, zone)
	if !ok {
		return equipment.Partial
	}
	p.hasClock, p.clock, p.zone = true, stamp, zone
	return equipment.OK
}

func (p *liveLogParser) parseLine(f []string) equipment.Code {
	if !p.hasClock || len(f) != 5 || len(p.lines) >= liveLogMaxEntries {
		return equipment.Partial
	}
	id, ok := parseRouterHexID(f[1])
	if !ok {
		return equipment.Partial
	}
	rawTime, ok := parsePrefixedText(f[2])
	if !ok {
		return equipment.Partial
	}
	topics, ok := parsePrefixedText(f[3])
	if !ok {
		return equipment.Partial
	}
	message, ok := parsePrefixedText(f[4])
	if !ok {
		return equipment.Partial
	}
	at, ok := parseLogEntryTime(rawTime, p.clock, p.zone)
	if !ok {
		return equipment.Partial
	}
	p.lines = append(p.lines, equipment.LogLine{
		ID:      id,
		At:      at.UTC(),
		Topics:  topics,
		Message: strings.TrimRight(message, " \r"),
	})
	return equipment.OK
}

func (p *liveLogParser) parseFooter(f []string) equipment.Code {
	if !p.hasClock || len(f) != 4 {
		return equipment.Partial
	}
	count, err := strconv.Atoi(f[1])
	if err != nil || count != len(p.lines) {
		return equipment.Partial
	}
	maxID, ok := parseRouterHexID(f[2])
	if !ok {
		return equipment.Partial
	}
	limited, ok := routeros.Bool(f[3], false)
	if !ok || limited == nil {
		return equipment.Partial
	}
	p.maxID, p.limited, p.ended = maxID, *limited, true
	return equipment.OK
}

func parseRouterZone(raw string) (*time.Location, bool) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, false
	}
	if v > math.MaxInt32 && v <= math.MaxUint32 {
		v = int64(int32(uint32(v)))
	}
	if v < -86400 || v > 86400 {
		return nil, false
	}
	return time.FixedZone("router", int(v)), true
}

func parseRouterClock(dateStr, timeStr string, zone *time.Location) (time.Time, bool) {
	combined := dateStr + " " + timeStr
	for _, layout := range []string{"2006-01-02 15:04:05", "Jan/02/2006 15:04:05"} {
		if stamp, err := time.ParseInLocation(layout, combined, zone); err == nil {
			return stamp, true
		}
	}
	return time.Time{}, false
}

func parseRouterHexID(raw string) (uint64, bool) {
	if !strings.HasPrefix(raw, "*") || len(raw) < 2 {
		return 0, false
	}
	v, err := strconv.ParseUint(raw[1:], 16, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func parsePrefixedText(raw string) (string, bool) {
	if !strings.HasPrefix(raw, "=") {
		return "", false
	}
	return routeros.Unescape(raw[1:])
}

func parseLogEntryTime(raw string, clock time.Time, zone *time.Location) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if stamp, err := time.ParseInLocation("2006-01-02 15:04:05", s, zone); err == nil {
		return stamp, true
	}
	if stamp, err := time.Parse("15:04:05", s); err == nil {
		cand := time.Date(clock.Year(), clock.Month(), clock.Day(),
			stamp.Hour(), stamp.Minute(), stamp.Second(), 0, zone)
		if cand.After(clock) {
			cand = cand.AddDate(0, 0, -1)
		}
		return cand, true
	}
	return parseMonthDayLogTime(s, clock, zone)
}

func parseMonthDayLogTime(s string, clock time.Time, zone *time.Location) (time.Time, bool) {
	if cand, ok := parseYearRelative(clock, zone, func(year int) (string, string) {
		return "2006-01-02 15:04:05", fmt.Sprintf("%04d-%s", year, s)
	}); ok {
		return cand, true
	}
	parts := strings.SplitN(s, " ", 2)
	if len(parts) != 2 {
		return time.Time{}, false
	}
	return parseYearRelative(clock, zone, func(year int) (string, string) {
		return "Jan/02/2006 15:04:05", fmt.Sprintf("%s/%04d %s", parts[0], year, parts[1])
	})
}

func parseYearRelative(
	clock time.Time, zone *time.Location, format func(int) (string, string),
) (time.Time, bool) {
	layout, candidateStr := format(clock.Year())
	if cand, err := time.ParseInLocation(layout, candidateStr, zone); err == nil {
		if !cand.After(clock) {
			return cand, true
		}
		prevLayout, prevStr := format(clock.Year() - 1)
		if prev, errPrev := time.ParseInLocation(prevLayout, prevStr, zone); errPrev == nil {
			return prev, true
		}
		return time.Time{}, false
	}
	prevLayout, prevStr := format(clock.Year() - 1)
	if prev, err := time.ParseInLocation(prevLayout, prevStr, zone); err == nil && !prev.After(clock) {
		return prev, true
	}
	return time.Time{}, false
}
