package equipment

func PPValidState(state string) bool {
	return state == "" || state == "ONLINE" || state == "OFFLINE" || state == "BLOCKED"
}

func PPValidSort(sort string) bool {
	switch sort {
	case "signal_ap", "signal_cpe", "linked_ap", "absent_end", "client", "mtu", "download", "upload", "",
		"login",
		"address",
		"uptime",
		"row",
		"state",
		"plan",
		"caller_id",
		"vlan",
		"service",
		"interface",
		"session_id",
		"duplicates",
		"linked_device":
		return true
	}
	return false
}

// Filtering deltas preserves the complete source comparison, including retained
// OFFLINE records and ambiguity. A base-only delta keeps its recorded state.
func PPDeltaMatchesQuery(delta PPDelta, query *PPQuery) bool {
	if query == nil {
		return true
	}
	if query.Category != "" && query.Category != delta.Category {
		return false
	}
	if query.State == "" {
		return true
	}
	session := delta.Target
	if session == nil {
		session = delta.Base
	}
	if session == nil {
		return false
	}
	state := session.State
	if state == "" {
		state = "ONLINE"
	}
	return state == query.State
}
