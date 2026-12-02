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
	observedAt string
}

type sessionContext struct {
	links   map[string]equipment.RadioLink
	signals map[string]apSignalReading
	san     *Sanitizer
}

func buildSessions(data SourceData, san *Sanitizer) ([]Session, string) {
	ctx := sessionContext{
		links:   indexRadioLinks(data.RadioLinks),
		signals: indexAPSignals(data.APReadings),
		san:     san,
	}
	var out []Session
	var latestObs time.Time
	for _, batch := range data.ConcentratorSessions {
		if ts, ok := parseTimestamp(batch.ObservedAt); ok && ts.After(latestObs) {
			latestObs = ts
		}
		rows := append([]equipment.PPRow(nil), batch.Rows...)
		pppoe.MarkBlocked(rows, data.PPPCatalog)
		readAt, hasReadAt := parseTimestamp(batch.ObservedAt)
		for _, row := range rows {
			if strings.TrimSpace(row.Login) == "" {
				continue
			}
			out = append(out, buildSessionItem(batch.ConcentratorID, row, readAt, hasReadAt, ctx))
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

func buildSessionItem(
	concentratorID string, row equipment.PPRow, readAt time.Time, hasReadAt bool, ctx sessionContext,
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
	return Session{
		Login:          ctx.san.Sanitize(row.Login),
		ConcentratorID: concentratorID,
		CPEMAC:         cpeMAC,
		APID:           apID,
		State:          state,
		StateOrigin:    origin,
		Since:          deriveSessionSince(row, readAt, hasReadAt),
		Signal:         deriveSessionSignal(apID, cpeMAC, ctx.signals),
	}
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
	sig.DBM = &val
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
				out[r.DeviceID+"\x00"+mac] = apSignalReading{dbm: dbm, observedAt: at}
			}
		}
	}
	return out
}

func extractClientSignal(c equipment.RadioClient, fallbackAt string) (float64, string, bool) {
	for _, m := range c.Metrics {
		if m.Name == "signal" || m.Unit == "dBm" {
			at := m.At
			if at == "" {
				at = fallbackAt
			}
			return m.Value, at, true
		}
	}
	return 0, "", false
}
