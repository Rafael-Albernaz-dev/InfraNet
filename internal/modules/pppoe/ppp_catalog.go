package pppoe

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func ValidPPPQuery(q *equipment.PPPQuery) bool {
	if q == nil {
		return false
	}
	switch q.Screen {
	case "sessions", "servers", "secrets", "profiles", "l2tp", "removed":
	default:
		return false
	}
	if !utf8.ValidString(q.Search) || utf8.RuneCountInString(q.Search) > 160 || len(q.Filters) > 8 {
		return false
	}
	if q.PageSize != 0 && q.PageSize != 25 && q.PageSize != 50 && q.PageSize != 100 && q.PageSize != 200 {
		return false
	}
	if q.Sort != "" && !PPPColumn(q.Sort) {
		return false
	}
	return validPPPFilters(q.Filters)
}

func PPPColumn(key string) bool {
	switch key {
	case "name", "client", "concentrator", "service", "profile", "state", "interface", "vlan", "mtu", "mru", "authentication",
		"rate", "local_address", "remote_address", "only_one", "caller_id", "last_logged_out",
		"last_caller_id", "last_disconnect_reason",
		"signal_ap", "signal_cpe", "registration", "peak", "drop", "aps", "absent_end",
		"online", "registrations", "address", "download", "upload",
		"uptime", "session_id", "duplicates", "linked_device":
		return true
	}
	return false
}

func (s *Service) handlePPPList(ctx context.Context, q Command, in PPInput, v *PPView) Code {
	if in.DeviceID != "" && !access.ValidCompanyID(in.DeviceID) {
		return Invalid
	}
	if !ValidPPPQuery(in.PPPQuery) {
		return Invalid
	}
	entries, code := s.pppSnapshot(ctx, q.Scope.Profile, in, v)
	if code != OK {
		return code
	}
	v.Options = PPPOptions(entries, in.PPPQuery.Screen)
	v.Counts = PPPListCounts(entries, in.PPPQuery.Screen)
	size := in.PPPQuery.PageSize
	if size == 0 {
		size = 50
	}
	v.Entries, v.Total, code = filterPPP(entries, in.PPPQuery, in.Offset, size)
	if code != OK {
		return code
	}
	v.NextOffset = in.Offset + len(v.Entries)
	v.More = v.NextOffset < v.Total
	return OK
}

func pppScreenKind(screen string) string {
	kinds := map[string]string{
		"sessions": "session", "servers": "server", "secrets": "secret",
		"profiles": "profile", "l2tp": "l2tp", "removed": "removed",
	}
	return kinds[screen]
}

type pppOrder struct {
	index int
	value string
	tie   string
}

func filterPPP(
	entries []equipment.PPPEntry, q *equipment.PPPQuery, offset, size int,
) ([]equipment.PPPEntry, int, Code) {
	order := matchingPPPEntries(entries, q)
	total := len(order)
	if offset > total {
		return nil, total, CursorInvalid
	}
	selected := order[offset:min(total, offset+size)]
	out := make([]equipment.PPPEntry, 0, len(selected))
	for _, match := range selected {
		out = append(out, entries[match.index])
	}
	return out, total, OK
}

func matchingPPPEntries(entries []equipment.PPPEntry, q *equipment.PPPQuery) []pppOrder {
	kind := pppScreenKind(q.Screen)
	order := make([]pppOrder, 0, len(entries))
	for i := range entries {
		entry := &entries[i]
		if entry.Kind != kind || !matchesPPP(*entry, q) {
			continue
		}
		value := entry.Concentrator + entry.Name
		if q.Sort != "" {
			value = PPPValues(*entry)[q.Sort]
		}
		order = append(order, pppOrder{index: i, value: value, tie: entry.DeviceID + entry.ID})
	}
	numeric := pppNumericColumn(q.Sort)
	sort.SliceStable(order, func(i, j int) bool { return lessPPP(order[i], order[j], numeric, q.Desc) })
	return order
}

func (s *Service) handlePPPSummary(ctx context.Context, q Command, in PPInput, v *PPView) Code {
	if !access.ValidCompanyID(in.DeviceID) {
		return Invalid
	}
	entries, code := s.pppSnapshot(ctx, q.Scope.Profile, in, v)
	if code != OK {
		return code
	}
	summary := summarizePPPEntries(entries)
	now := s.inv.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	summary.DropsToday, code = s.inv.Store.(equipment.PPPCatalogStore).PPPDropsToday(ctx, q.Scope.Profile, in.DeviceID, PPTime(start))
	v.Summary = &summary
	return code
}

func summarizePPPEntries(entries []equipment.PPPEntry) equipment.PPPSummary {
	summary := equipment.PPPSummary{}
	plans := map[string]bool{}
	for _, e := range entries {
		switch e.Kind {
		case "session":
			if e.State == "OFFLINE" {
				summary.Offline++
			} else {
				summary.Online++
				if e.Profile != "" {
					plans[e.Profile] = true
				}
			}
		case "secret":
			summary.Wallet++
			if e.State == "" {
				summary.NeverSeen++
			}
			if e.Blocked {
				summary.Blocked++
			}
		case "server":
			accumulateServerSummary(&summary, e)
		}
	}
	summary.Plans = len(plans)
	return summary
}

func accumulateServerSummary(summary *equipment.PPPSummary, e equipment.PPPEntry) {
	summary.Servers++
	if len(e.APs) == 0 {
		summary.UnlinkedServers++
	}
	if e.Drop != nil && *e.Drop >= 50 && e.Peak != nil && *e.Peak >= 5 {
		summary.FallingServers++
	}
	if PPPValues(e)["state"] == "Inválido" {
		summary.InvalidServers++
	}
}

func PPPOptions(entries []equipment.PPPEntry, screen string) map[string][]string {
	kind := pppScreenKind(screen)
	sets := map[string]map[string]bool{}
	hasKind := false
	for _, e := range entries {
		if e.Kind != kind {
			continue
		}
		hasKind = true
		collectPPPEntryOptions(sets, screen, e)
	}
	addDefaultStateOptions(sets, screen, hasKind)
	out := map[string][]string{}
	for key, values := range sets {
		for value := range values {
			out[key] = append(out[key], value)
		}
		sort.Strings(out[key])
	}
	return out
}

func collectPPPEntryOptions(sets map[string]map[string]bool, screen string, e equipment.PPPEntry) {
	addPPPOption(sets, "concentrator", e.Concentrator)
	switch screen {
	case "sessions":
		addPPPOption(sets, "state", e.State)
		addPPPOption(sets, "profile", e.Profile)
		addPPPOption(sets, "service", e.Service)
		if e.VLAN != nil {
			addPPPOption(sets, "vlan", strconv.Itoa(*e.VLAN))
		}
		if e.Session != nil {
			addPPPOption(sets, "duplicates", pppSessionDuplicates(*e.Session))
		}
	case "servers":
		addPPPOption(sets, "state", serverState(e))
		addPPPOption(sets, "aps", serverLinkState(e))
	case "secrets", "removed":
		addPPPOption(sets, "profile", e.Profile)
		addPPPOption(sets, "last_disconnect_reason", e.LastReason)
		if e.Kind == "secret" {
			addPPPOption(sets, "registration", registrationState(e.Disabled))
			addPPPOption(sets, "state", pppSecretState(e))
		} else {
			addPPPOption(sets, "registration", removedPPPRegistration)
		}
	}
}

func addPPPOption(sets map[string]map[string]bool, key, value string) {
	if value == "" {
		return
	}
	if sets[key] == nil {
		sets[key] = map[string]bool{}
	}
	sets[key][value] = true
}

func addDefaultStateOptions(sets map[string]map[string]bool, screen string, hasKind bool) {
	if !hasKind || (screen != "sessions" && screen != "secrets") {
		return
	}
	if sets["state"] == nil {
		sets["state"] = map[string]bool{}
	}
	sets["state"]["ONLINE"] = true
	sets["state"]["OFFLINE"] = true
	sets["state"]["Bloqueado"] = true
	if screen == "secrets" {
		sets["state"]["Sem sessão vista"] = true
	}
}

func pppNumericColumn(column string) bool {
	switch column {
	case "signal_ap", "signal_cpe", "online", "registrations", "vlan", "mtu", "mru", "download", "upload", "peak", "drop":
		return true
	}
	return false
}

func validPPPFilters(filters map[string]string) bool {
	for key, value := range filters {
		if !PPPColumn(key) || len(value) > 256 {
			return false
		}
	}
	return true
}
func matchesPPP(e equipment.PPPEntry, q *equipment.PPPQuery) bool {
	if q.Search == "" && len(q.Filters) == 0 {
		return true
	}
	values := PPPValues(e)
	for key, want := range q.Filters {
		if want != "" && !matchesPPPFilter(e, key, want, values) {
			return false
		}
	}
	if q.Search == "" {
		return true
	}
	all := []string{}
	for _, value := range values {
		all = append(all, value)
	}
	return strings.Contains(strings.ToLower(strings.Join(all, "\x00")), strings.ToLower(q.Search))
}

func matchesPPPFilter(e equipment.PPPEntry, key, want string, values map[string]string) bool {
	if key == "state" && want == "Bloqueado" {
		return e.Kind != "removed" && e.Blocked
	}
	return pppFilterValue(e, key, values) == want
}
func lessPPP(x, y pppOrder, numeric, desc bool) bool {
	a, b := x.value, y.value
	if a == "" || b == "" {
		return a != "" && b == ""
	}
	if numeric {
		return lessPPPNumeric(a, b, x.tie, y.tie, desc)
	}
	if a == b {
		return x.tie < y.tie
	}
	if desc {
		return a > b
	}
	return a < b
}

func lessPPPNumeric(a, b, xid, yid string, desc bool) bool {
	x, xe := strconv.ParseFloat(a, 64)
	y, ye := strconv.ParseFloat(b, 64)
	if xe != nil || ye != nil || math.IsNaN(x) || math.IsNaN(y) || x == y {
		return xid < yid
	}
	if desc {
		return x > y
	}
	return x < y
}

func pppFilterValue(e equipment.PPPEntry, key string, values map[string]string) string {
	if key == "aps" && e.Kind == "server" {
		return serverLinkState(e)
	}
	if key == "state" && e.Kind == "secret" {
		return pppSecretState(e)
	}
	return values[key]
}

func serverLinkState(e equipment.PPPEntry) string {
	if len(e.APs) == 0 {
		return "Sem AP ligado"
	}
	return "Com AP ligado"
}

func pppSecretState(e equipment.PPPEntry) string {
	if e.State == "" {
		return "Sem sessão vista"
	}
	return e.State
}

func PPPListCounts(entries []equipment.PPPEntry, screen string) map[string]int {
	if screen == "sessions" {
		return pppSessionCounts(entries)
	}
	if screen == "secrets" || screen == "removed" {
		return pppSecretCounts(entries)
	}
	return nil
}

func pppSessionCounts(entries []equipment.PPPEntry) map[string]int {
	counts := map[string]int{"ONLINE": 0, "OFFLINE": 0, "BLOCKED": 0}
	known := false
	for _, e := range entries {
		if e.Kind != "session" {
			continue
		}
		known = true
		if e.State == "OFFLINE" {
			counts["OFFLINE"]++
			continue
		}
		counts["ONLINE"]++
		if e.Blocked {
			counts["BLOCKED"]++
		}
	}
	if !known {
		return nil
	}
	return counts
}

func pppSecretCounts(entries []equipment.PPPEntry) map[string]int {
	counts := map[string]int{"TOTAL": 0, "BLOCKED": 0, "BLOCKED_SECRETS": 0, "DISABLED": 0, "REMOVED": 0, "POOLS": 0}
	for _, e := range entries {
		switch e.Kind {
		case "secret":
			counts["TOTAL"]++
			if e.Blocked {
				counts["BLOCKED"]++
			}
			if BlockedSecret(e) {
				counts["BLOCKED_SECRETS"]++
			}
			if e.Disabled != nil && *e.Disabled {
				counts["DISABLED"]++
			}
		case "removed":
			counts["REMOVED"]++
		case "pool":
			counts["POOLS"]++
		}
	}
	return counts
}
