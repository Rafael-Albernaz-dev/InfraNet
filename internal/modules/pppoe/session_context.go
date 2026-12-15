package pppoe

import (
	"infradesktop/internal/modules/equipment"
	"strings"
	"time"
	"unicode"
)

// CarryContext joins only a continuing remote session, never a login on its own.
// A minimal counter projection is not a new context reading.
func CarryContext(previous, current []PPRow) {
	by := map[string]*PPContext{}
	for _, row := range previous {
		if row.RemoteID != "" && row.SessionID != "" {
			by[SessionKey(row)] = row.Context
		}
	}
	for i := range current {
		row := &current[i]
		if row.RemoteID == "" || row.SessionID == "" || HasSessionContext(row.Context) {
			continue
		}
		old := by[SessionKey(*row)]
		if old == nil {
			continue
		}
		copy := *old
		if old.VLAN != nil {
			n := *old.VLAN
			copy.VLAN = &n
		}
		if row.Context != nil {
			copy.Association = row.Context.Association
			if row.Context.Interface != "" {
				copy.Interface = row.Context.Interface
			}
		}
		row.Context = &copy
	}
}

func HasSessionContext(c *PPContext) bool {
	return c != nil && (c.SecretState != "" || c.Profile != "" || c.Service != "" || c.VLAN != nil)
}

func NeedsSessionContext(rows []PPRow, last, now time.Time) bool {
	if !last.IsZero() && now.Sub(last) < 5*time.Minute {
		return false
	}
	for _, row := range rows {
		if row.State != "OFFLINE" && !HasSessionContext(row.Context) {
			return true
		}
	}
	return false
}

// ClientName remains local to the operator's company. Normalize whitespace
// before applying the display ceiling so control characters never reach a cell.
func ClientName(comment string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, comment)
	clean = strings.TrimSpace(clean)
	if len(clean) >= 4 && strings.EqualFold(clean[:4], "SGP:") {
		clean = clean[4:]
	}
	clean = strings.Join(strings.Fields(clean), " ")
	runes := []rune(clean)
	if len(runes) > 120 {
		return string(runes[:120])
	}
	return clean
}

// Session IDs can be reused after reboot. A regressed or unknown router clock
// cannot justify inheriting a plan from an earlier router session.
func CarryObservationContext(previous, current *PPObservation) {
	if previous == nil || current == nil {
		return
	}
	a, b := previous.Provenance, current.Provenance
	if a.Version != b.Version || !a.RouterUptime.Known || !b.RouterUptime.Known || b.RouterUptime.Max < a.RouterUptime.Min {
		return
	}
	CarryContext(previous.Rows, current.Rows)
}

// A disabled secret can still be the ERP's local copy when RADIUS authenticates.
// Keep the login exact and scoped to the concentrator. Never choose between duplicates.
func applyCatalogProfiles(rows []PPRow, catalog []equipment.PPPEntry) {
	byLogin := make(map[string]registrationMatch)
	for _, entry := range catalog {
		if entry.Kind != "secret" || (entry.Service != "any" && entry.Service != "pppoe" && entry.Service != "") {
			continue
		}
		m := byLogin[entry.Name]
		m.add(entry)
		byLogin[entry.Name] = m
	}
	for i := range rows {
		row := &rows[i]
		m := byLogin[row.Login]
		row.Client, row.CatalogProfile = "", ""
		row.CatalogAmbiguous = m.count > 1 && m.active != 1
		row.CatalogMissing = m.count == 0 && row.Login != "" && (row.Context == nil || row.Context.SecretState == "none")
		if m.count == 1 || m.active == 1 {
			row.Client, row.CatalogProfile = m.client, m.profile
		}
	}
}

// Match the router projection: one enabled secret wins over disabled copies.
type registrationMatch struct {
	count, active   int
	client, profile string
}

func (m *registrationMatch) add(entry equipment.PPPEntry) {
	m.count++
	if entry.Disabled != nil && !*entry.Disabled {
		m.active++
	} else if m.active > 0 {
		return
	}
	m.client = entry.Client
	if entry.Disabled != nil {
		m.profile = entry.Profile
	}
}
