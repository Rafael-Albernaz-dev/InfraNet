package deviceparse

import (
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const liveCommandPrefix = `:local ppSer ""; :do {:set ppSer [/system routerboard get serial-number]} on-error={}; ` +
	`:put ("L\t1\t".[/system resource get uptime]."\t".[/system resource get cpu-load]."\t".`
const LiveConcentratorScript = liveCommandPrefix + `[:len [/ppp active find where service=pppoe]]."\t".` +
	`[/system identity get name]."\t".[/system resource get version]."\t".[/system resource get board-name]."\t".$ppSer)`
const LiveAPScript = liveCommandPrefix + `[:len [/interface wireless registration-table find]]."\t".` +
	`[/system identity get name]."\t".[/system resource get version]."\t".[/system resource get board-name]."\t".$ppSer)`

func ParseLiveReading(output string) (pulse.Reading, pulse.ReadFault) {
	fields := strings.Split(strings.TrimRight(output, "\r\n"), "\t")
	if !validLiveHeader(fields) {
		return pulse.Reading{}, pulse.ReadLost
	}
	uptime, cpu, clients, ok := parseLiveMetrics(fields)
	if !ok {
		return pulse.Reading{}, pulse.ReadLost
	}
	identity, firmware, model, serial := parseLiveIdentity(fields)
	return pulse.Reading{Identity: identity,
			Firmware: firmware,
			Model:    model,
			Serial:   serial,
			CPU:      cpu,
			Clients:  clients,
			Uptime:   uptime},
		pulse.ReadOK
}

func validLiveHeader(fields []string) bool {
	switch len(fields) {
	case 5, 6, 8, 9:
		return fields[0] == "L" && fields[1] == "1"
	default:
		return false
	}
}

func parseLiveMetrics(fields []string) (time.Duration, int, int, bool) {
	uptime := pppoeparse.ParsePPDuration(fields[2])
	cpu, errCPU := strconv.Atoi(fields[3])
	clients, errClients := strconv.Atoi(fields[4])
	if !uptime.Known || !routeros.Decimal(fields[3]) || !routeros.Decimal(fields[4]) ||
		errCPU != nil || errClients != nil || cpu < 0 || cpu > 100 || clients < 0 {
		return 0, 0, 0, false
	}
	return time.Duration(uptime.Min), cpu, clients, true
}

func parseLiveIdentity(fields []string) (identity, firmware, model, serial string) {
	if len(fields) >= 6 {
		identity = cleanLiveText(fields[5])
	}
	if len(fields) >= 8 {
		firmware = cleanLiveText(fields[6])
		model = cleanLiveText(fields[7])
	}
	if len(fields) == 9 {
		serial = cleanLiveText(fields[8])
	}
	return identity, firmware, model, serial
}

func cleanLiveText(raw string) string {
	trimmed := strings.TrimFunc(raw, func(r rune) bool {
		return unicode.IsSpace(r) && !unicode.IsControl(r)
	})
	if trimmed == "" || !equipment.ValidText(trimmed, 128) {
		return ""
	}
	return trimmed
}
