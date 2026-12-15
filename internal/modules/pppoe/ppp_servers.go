package pppoe

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"sort"
)

func (s *Service) enrichPPPRead(
	ctx context.Context, company string, catalog []equipment.PPPEntry, sessions pppSessionSnapshot,
	names map[string]string, query *equipment.PPPQuery,
) Code {
	if query == nil || query.Screen == "servers" {
		if code := s.enrichPPPServers(ctx, company, catalog, sessions, names); code != OK {
			return code
		}
		for i := range catalog {
			applyServerDrop(&catalog[i])
		}
		return OK
	}
	switch query.Screen {
	case "sessions", "secrets":
		return s.enrichPPPClientLinks(ctx, company, catalog, sessions.all, names)
	default:
		return OK
	}
}

func (s *Service) enrichPPPClientLinks(
	ctx context.Context, company string, catalog, sessions []equipment.PPPEntry, names map[string]string,
) Code {
	devices := catalogServerDevices(catalog)
	if len(devices) == 0 {
		return OK
	}
	store := s.inv.Store.(equipment.PPPCatalogStore)
	index := indexLinkSessions(sessions)
	for device := range devices {
		links, code := store.PPPRadioLinks(ctx, company, device)
		if code != OK {
			return code
		}
		for _, link := range links {
			applyPPPSessionLink(link, index, names)
		}
	}
	return OK
}

func (s *Service) enrichPPPServers(
	ctx context.Context, company string, catalog []equipment.PPPEntry, sessions pppSessionSnapshot, names map[string]string,
) Code {
	devices := catalogServerDevices(catalog)
	if len(devices) == 0 {
		return OK
	}
	store := s.inv.Store.(equipment.PPPCatalogStore)
	groups, code := catalogServerGroups(ctx, store, company, devices, sessions.observations)
	if code != OK {
		return code
	}
	bindings := []equipment.InterfaceAPs{}
	if store, ok := s.inv.Store.(equipment.EnlaceStore); ok {
		var code Code
		bindings, code = store.InterfaceAPs(ctx, company)
		if code != OK {
			return code
		}
	}
	linkedAPs := make(map[string]map[string]map[string]bool, len(devices))
	sessionIndex := indexLinkSessions(sessions.all)
	for i := range catalog {
		e := &catalog[i]
		if e.Kind != "server" {
			continue
		}
		interfaces, found := linkedAPs[e.DeviceID]
		if !found {
			links, code := store.PPPRadioLinks(ctx, company, e.DeviceID)
			if code != OK {
				return code
			}
			interfaces = linkPPPSessions(e.DeviceID, links, sessionIndex, names)
			linkedAPs[e.DeviceID] = interfaces
		}
		aps := configuredServerAPs(e, bindings, names, interfaces[e.Interface])
		for ap := range aps {
			e.APs = append(e.APs, ap)
		}
		sort.Strings(e.APs)
		serverPeak(e, groups[e.DeviceID])
	}
	return OK
}

func catalogServerGroups(
	ctx context.Context, store equipment.PPPCatalogStore, company string,
	devices map[string]bool, observations map[string]*equipment.PPObservation,
) (map[string][]equipment.PPGroup, Code) {
	groups := make(map[string][]equipment.PPGroup, len(devices))
	for device := range devices {
		observation := observations[device]
		if observation == nil {
			continue
		}
		deviceGroups, code := store.PPContextGroups(ctx, company, device, observation)
		if code != OK {
			return nil, code
		}
		groups[device] = deviceGroups
	}
	return groups, OK
}

func catalogServerDevices(catalog []equipment.PPPEntry) map[string]bool {
	devices := map[string]bool{}
	for _, entry := range catalog {
		if entry.Kind == "server" {
			devices[entry.DeviceID] = true
		}
	}
	return devices
}

func indexLinkSessions(sessions []equipment.PPPEntry) map[string][]*equipment.PPPEntry {
	index := make(map[string][]*equipment.PPPEntry)
	for i := range sessions {
		session := &sessions[i]
		key := entryKey(session.DeviceID, session.Name)
		index[key] = append(index[key], session)
	}
	return index
}

func linkPPPSessions(
	device string, links []equipment.RadioLink, sessions map[string][]*equipment.PPPEntry, names map[string]string,
) map[string]map[string]bool {
	interfaces := make(map[string]map[string]bool)
	for _, link := range links {
		ap := names[link.AP]
		applyPPPSessionLink(link, sessions, names)
		if ap != "" {
			addServerLinkAPs(interfaces, sessions[entryKey(device, link.Login)], ap)
		}
	}
	return interfaces
}

func applyPPPSessionLink(
	link equipment.RadioLink, sessions map[string][]*equipment.PPPEntry, names map[string]string,
) {
	for _, entry := range sessions[entryKey(link.Concentrator, link.Login)] {
		if entry.Session != nil {
			entry.Session.LinkedDeviceID, entry.Session.LinkedDeviceName = link.CPE, names[link.CPE]
		}
	}
}

func addServerLinkAPs(interfaces map[string]map[string]bool, sessions []*equipment.PPPEntry, ap string) {
	for _, session := range sessions {
		if interfaces[session.Interface] == nil {
			interfaces[session.Interface] = make(map[string]bool)
		}
		interfaces[session.Interface][ap] = true
	}
}

func serverPeak(e *equipment.PPPEntry, groups []equipment.PPGroup) {
	for _, g := range groups {
		if g.Service == e.Service && g.VLAN != nil && e.VLAN != nil && *g.VLAN == *e.VLAN {
			e.Peak = g.Peak
		}
	}
}

func configuredServerAPs(e *equipment.PPPEntry, bindings []equipment.InterfaceAPs,
	names map[string]string, aps map[string]bool,
) map[string]bool {
	for _, binding := range bindings {
		if binding.Concentrator == e.DeviceID && binding.Interface == e.Interface {
			aps = map[string]bool{}
			e.APDevices = map[string]string{}
			for _, id := range binding.APs {
				if names[id] != "" {
					aps[names[id]] = true
					e.APDevices[id] = names[id]
				}
			}
		}
	}
	return aps
}
