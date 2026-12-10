package atlassync

import (
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"sort"
	"strings"
	"time"
)

type apSignalReading struct {
	dbm        float64
	cpeDBM     *float64
	observedAt string
}

type sessionContext struct {
	links   map[string]equipment.RadioLink
	signals map[string]apSignalReading
}

func buildSessions(data SourceData) ([]Session, string) {
	ctx := sessionContext{
		links:   indexRadioLinks(data.RadioLinks),
		signals: indexAPSignals(data.APReadings),
	}
	var out []Session
	var latestObs time.Time
	for _, batch := range data.ConcentratorSessions {
		readAt, hasReadAt := parseTimestamp(batch.ObservedAt)
		if hasReadAt && readAt.After(latestObs) {
			latestObs = readAt
		}
		obsAt := formatTimeOrEmpty(readAt)
		rows := append([]equipment.PPRow(nil), batch.Rows...)
		pppoe.MarkBlocked(rows, data.PPPCatalog)
		for _, row := range rows {
			if strings.TrimSpace(row.Login) == "" {
				continue
			}
			out = append(out, buildSessionItem(batch.ConcentratorID, row, readAt, hasReadAt, obsAt, ctx))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ConcentratorID != out[j].ConcentratorID {
			return out[i].ConcentratorID < out[j].ConcentratorID
		}
		return out[i].Login < out[j].Login
	})
	return out, formatTimeOrEmpty(latestObs)
}

// BuildLiveReadSession uses the same Atlas projection as a session snapshot.
func BuildLiveReadSession(
	device string, row equipment.PPRow, at time.Time, links []equipment.RadioLink, readings []equipment.RadioReading,
) Session {
	ctx := sessionContext{links: indexRadioLinks(links), signals: indexAPSignals(readings)}
	return buildSessionItem(device, row, at, !at.IsZero(), at.UTC().Format(time.RFC3339Nano), ctx)
}

func buildSessionItem(
	concentratorID string, row equipment.PPRow, readAt time.Time, hasReadAt bool, obsAt string, ctx sessionContext,
) Session {
	state, origin := deriveSessionState(row)
	link, hasLink := ctx.links[sessionLinkKey(concentratorID, row.Login)]
	var cpeMAC, apID *string
	if hasLink {
		if mac := NormalizeMAC(link.MAC); mac != "" {
			cpeMAC = &mac
		}
		if ap := strings.TrimSpace(link.AP); ap != "" {
			apID = &ap
		}
	}
	var ipAddr *string
	if state != SessionOffline {
		ipAddr = nonEmptyPtr(row.Address)
	}
	return Session{
		Login:          row.Login,
		ConcentratorID: concentratorID,
		IPAddress:      ipAddr,
		CallerID:       nonEmptyPtr(row.Caller),
		CPEMAC:         cpeMAC,
		APID:           apID,
		State:          state,
		StateOrigin:    origin,
		Since:          deriveSessionSince(row, readAt, hasReadAt),
		ObservedAt:     obsAt,
		Signal:         deriveSessionSignal(apID, cpeMAC, ctx.signals),
	}
}

func nonEmptyPtr(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func deriveSessionState(row equipment.PPRow) (SessionState, Origin) {
	if row.Blocked {
		return SessionBlocked, OriginInferred
	}
	switch strings.ToUpper(strings.TrimSpace(row.State)) {
	case "", string(SessionOnline):
		return SessionOnline, OriginMeasured
	case string(SessionOffline):
		return SessionOffline, OriginMeasured
	default:
		return SessionUnknown, OriginUnknown
	}
}

func deriveSessionSince(row equipment.PPRow, readAt time.Time, hasReadAt bool) *string {
	if strings.EqualFold(strings.TrimSpace(row.State), string(SessionOffline)) {
		if ts := normalizeTimestampPtr(row.AbsentStart); ts != nil {
			return ts
		}
		return normalizeTimestampPtr(row.AbsentEnd)
	}
	if !hasReadAt {
		return nil
	}
	connected := pppoe.ConnectedAt(row, readAt)
	return normalizeTimestampPtr(connected)
}

func deriveSessionSignal(apID, cpeMAC *string, signals map[string]apSignalReading) Signal {
	sig := Signal{Medium: MediumRadio, Origin: OriginUnknown}
	if apID == nil || cpeMAC == nil {
		return sig
	}
	reading, ok := signals[*apID+"\x00"+*cpeMAC]
	if !ok {
		return sig
	}
	val := reading.dbm
	sig.DBM, sig.CPEDBM = &val, reading.cpeDBM
	sig.Origin = OriginMeasured
	sig.ObservedAt = normalizeTimestampPtr(reading.observedAt)
	return sig
}

func indexRadioLinks(links []equipment.RadioLink) map[string]equipment.RadioLink {
	out := make(map[string]equipment.RadioLink, len(links))
	for _, l := range links {
		if l.Concentrator == "" || l.Login == "" {
			continue
		}
		out[sessionLinkKey(l.Concentrator, l.Login)] = l
	}
	return out
}

func sessionLinkKey(concentratorID, login string) string {
	return concentratorID + "\x00" + login
}

func indexAPSignals(readings []equipment.RadioReading) map[string]apSignalReading {
	out := make(map[string]apSignalReading)
	for i := range readings {
		r := &readings[i]
		if r.DeviceID == "" || r.Perspective == "CPE" {
			continue
		}
		fallbackAt := equipment.APRegistrationAt(r)
		for _, c := range r.Clients {
			mac := NormalizeMAC(c.MAC)
			if mac == "" {
				continue
			}
			if dbm, at, ok := extractClientSignal(c, fallbackAt); ok {
				out[r.DeviceID+"\x00"+mac] = apSignalReading{dbm: dbm, cpeDBM: clientRemoteSignal(c, at, fallbackAt), observedAt: at}
			}
		}
	}
	return out
}

func extractClientSignal(c equipment.RadioClient, fallbackAt string) (float64, string, bool) {
	for _, m := range c.Metrics {
		if m.Name == "signal" {
			at := m.At
			if at == "" {
				at = fallbackAt
			}
			return m.Value, at, true
		}
	}
	return 0, "", false
}

func clientRemoteSignal(c equipment.RadioClient, at, fallbackAt string) *float64 {
	rxAt, valid := parseTimestamp(at)
	if !valid {
		return nil
	}
	for _, m := range c.Metrics {
		if m.Name != "remote_signal" || m.Quality == "unavailable" {
			continue
		}
		when := m.At
		if when == "" {
			when = fallbackAt
		}
		if txAt, ok := parseTimestamp(when); ok && txAt.Equal(rxAt) {
			return &m.Value
		}
	}
	return nil
}

func NormalizeMAC(raw string) string {
	hex := compactMAC(raw)
	if hex == "" {
		return ""
	}
	return hex[0:2] + ":" + hex[2:4] + ":" + hex[4:6] + ":" + hex[6:8] + ":" + hex[8:10] + ":" + hex[10:12]
}

func compactMAC(raw string) string {
	var b strings.Builder
	b.Grow(12)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == ':' || c == '-' || c == '.' || c == ' ' {
			continue
		}
		if !isHexByte(c) {
			return ""
		}
		b.WriteByte(upperASCII(c))
	}
	if b.Len() != 12 {
		return ""
	}
	return b.String()
}

func isHexByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func upperASCII(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}
