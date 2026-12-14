package inventory

import "infradesktop/internal/modules/equipment"

func projectPulsePolicies(st *State) *equipment.PulsePolicyCatalog {
	projectDeviceNames(st)
	catalog := &equipment.PulsePolicyCatalog{
		Default: st.ResolvePulsePolicy("", ""),
		Rules:   []equipment.PulsePolicyRule{}, Targets: []equipment.PulsePolicyOption{}, Devices: []equipment.PulsePolicyDevice{},
	}
	counts := map[equipment.PulsePolicySource]int{}
	populations := activeGroupCounts(st)
	for _, d := range st.Devices {
		if d.TrashedAt != "" {
			continue
		}
		projectDevicePulsePolicy(st, catalog, d, counts)
	}
	for _, g := range st.Groups {
		projectGroupPulsePolicy(st, catalog, g, counts, populations[g.ID])
	}
	return catalog
}

func projectDevicePulsePolicy(st *State, catalog *equipment.PulsePolicyCatalog, d Device, counts map[equipment.PulsePolicySource]int) {
	view := st.ResolvePulsePolicy(d.ID, d.GroupID)
	option := equipment.PulsePolicyOption{
		Target: equipment.PulsePolicyTarget{DeviceID: d.ID}, Name: d.Name, Role: d.Role, Revision: view.Own.Revision,
		Inherited: st.ResolvePulsePolicy("", d.GroupID).Effective,
	}
	readSSH := d.Transport == equipment.TransportSSH && (d.Role == equipment.RoleAP || d.Role == equipment.RoleConcentrator)
	if equipment.CollectionActive(d) {
		option.Devices = 1
		countPulseSources(counts, view.Sources, readSSH)
		catalog.Devices = append(catalog.Devices, equipment.PulsePolicyDevice{
			ID: d.ID, Name: d.Name, Group: GroupPath(st.Groups, d.GroupID), Role: d.Role, ReadSSH: readSSH,
			Policy: view.Effective, Sources: view.Sources,
		})
	}
	source := equipment.PulsePolicySource{Kind: "device", ID: d.ID}
	addPulsePolicyTarget(catalog, option, view, counts[source])
}

func projectGroupPulsePolicy(
	st *State, catalog *equipment.PulsePolicyCatalog, g Group, counts map[equipment.PulsePolicySource]int, devices int,
) {
	view := st.ResolvePulsePolicy("", g.ID)
	option := equipment.PulsePolicyOption{
		Target: equipment.PulsePolicyTarget{GroupID: g.ID}, Name: g.Name, Path: GroupPath(st.Groups, g.ID),
		Inherited: st.ResolvePulsePolicy("", g.Parent).Effective, Revision: view.Own.Revision, Devices: devices,
	}
	source := equipment.PulsePolicySource{Kind: "group", ID: g.ID}
	addPulsePolicyTarget(catalog, option, view, counts[source])
}

func addPulsePolicyTarget(
	catalog *equipment.PulsePolicyCatalog, option equipment.PulsePolicyOption, view equipment.PulsePolicyView, used int,
) {
	catalog.Targets = append(catalog.Targets, option)
	if view.Own.PulsePolicy != (equipment.PulsePolicy{}) {
		catalog.Rules = append(catalog.Rules, equipment.PulsePolicyRule{
			PulsePolicyOption: option, Policy: view.Own, Effective: view.Effective, InUse: used,
		})
	}
}

func countPulseSources(counts map[equipment.PulsePolicySource]int, sources equipment.PulsePolicySources, readSSH bool) {
	counts[sources.PingSeconds]++
	if sources.LossesToOffline != sources.PingSeconds {
		counts[sources.LossesToOffline]++
	}
	if readSSH && sources.ReadSeconds != sources.PingSeconds && sources.ReadSeconds != sources.LossesToOffline {
		counts[sources.ReadSeconds]++
	}
}

func activeGroupCounts(st *State) map[string]int {
	parents := make(map[string]string, len(st.Groups))
	for _, g := range st.Groups {
		parents[g.ID] = g.Parent
	}
	counts := make(map[string]int, len(st.Groups))
	for _, d := range st.Devices {
		if !equipment.CollectionActive(d) {
			continue
		}
		for group, depth := d.GroupID, 0; group != "" && depth < len(parents); group, depth = parents[group], depth+1 {
			counts[group]++
		}
	}
	return counts
}
