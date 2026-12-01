package pppoe

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"sort"
	"time"
)

const pppFreshWindow = 2 * time.Minute

func pppSourceFresh(readAt string, now time.Time) bool {
	if readAt == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, readAt)
	if err != nil {
		return false
	}
	return !now.After(at.Add(pppFreshWindow))
}

func (s *Service) pppSnapshot(ctx context.Context, company string, in PPInput, v *PPView) ([]equipment.PPPEntry, Code) {
	store, ok := s.inv.Store.(equipment.PPPCatalogStore)
	if !ok {
		return nil, Unavailable
	}
	entries, dates, limited, code := store.ReadPPPCatalog(ctx, company, in.DeviceID)
	if code != OK {
		return nil, code
	}
	state, code := s.inv.Store.ReadEquipment(ctx, company)
	if code != OK {
		return nil, code
	}
	names := equipment.DisplayNames(state.Devices)
	devices := pppDevices(state.Devices, in.DeviceID)
	filtered := []equipment.PPPEntry{}
	catalogByDevice := map[string][]equipment.PPPEntry{}
	for _, e := range entries {
		if devices[e.DeviceID].ID != "" {
			e.Concentrator = names[e.DeviceID]
			filtered = append(filtered, e)
			catalogByDevice[e.DeviceID] = append(catalogByDevice[e.DeviceID], e)
		}
	}
	removals, code := store.ReadPPPRemovals(ctx, company, in.DeviceID)
	if code != OK {
		return nil, code
	}
	removed := filterPPPRemovals(removals, devices, names)
	allSessions, liveSessions, sources, code := s.collectPPPSessions(ctx, company, devices, names, catalogByDevice, in)
	if code != OK {
		return nil, code
	}
	EnrichPPPEntries(filtered, allSessions)
	if code := s.enrichPPPServers(ctx, company, filtered, allSessions, names); code != OK {
		return nil, code
	}
	for i := range filtered {
		applyServerDrop(&filtered[i])
	}
	v.Sources = sources
	v.CatalogDates, v.CatalogLimited = dates, limited
	return append(append(filtered, liveSessions...), removed...), OK
}

func filterPPPRemovals(
	removals []equipment.PPPEntry, devices map[string]Device, names map[string]string,
) []equipment.PPPEntry {
	out := make([]equipment.PPPEntry, 0, len(removals))
	for _, r := range removals {
		if devices[r.DeviceID].ID != "" {
			r.Concentrator = names[r.DeviceID]
			r.Kind = "removed"
			out = append(out, r)
		}
	}
	return out
}

func (s *Service) collectPPPSessions(
	ctx context.Context, company string, devices map[string]Device,
	names map[string]string, catalogByDevice map[string][]equipment.PPPEntry, in PPInput,
) ([]equipment.PPPEntry, []equipment.PPPEntry, []equipment.PPPSource, Code) {
	now := time.Now()
	if s.inv.Now != nil {
		now = s.inv.Now()
	}
	freshOnly := in.PPPQuery != nil && in.PPPQuery.Screen == "sessions"
	ordered := sortedPPPDevices(devices, names)
	allSessions, liveSessions := []equipment.PPPEntry{}, []equipment.PPPEntry{}
	sources := make([]equipment.PPPSource, 0, len(ordered))
	for _, d := range ordered {
		rows, source, c := s.pppDeviceSessions(ctx, company, d, names[d.ID], catalogByDevice[d.ID], now)
		if c != OK {
			return nil, nil, nil, c
		}
		if equipment.CollectionActive(d) || (d.TrashedAt == "" && source.ReadAt != "") {
			sources = append(sources, source)
		}
		allSessions = append(allSessions, rows...)
		if !freshOnly || source.Fresh {
			liveSessions = append(liveSessions, rows...)
		}
	}
	return allSessions, liveSessions, sources, OK
}

func sortedPPPDevices(devices map[string]Device, names map[string]string) []Device {
	out := make([]Device, 0, len(devices))
	for _, d := range devices {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if names[out[i].ID] != names[out[j].ID] {
			return names[out[i].ID] < names[out[j].ID]
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func pppDevices(devices []Device, id string) map[string]Device {
	out := map[string]Device{}
	for _, d := range devices {
		if d.Role == equipment.RoleConcentrator && (id == "" || id == d.ID) {
			out[d.ID] = d
		}
	}
	return out
}

func (s *Service) pppDeviceSessions(
	ctx context.Context, company string, d Device, name string, catalog []equipment.PPPEntry, now time.Time,
) ([]equipment.PPPEntry, equipment.PPPSource, Code) {
	source := equipment.PPPSource{DeviceID: d.ID, Name: name}
	store := s.inv.Store.(PPStore)
	current, code := store.PPCurrent(ctx, company, d.ID)
	if code != OK {
		return nil, source, code
	}
	if current.Current == nil {
		return nil, source, OK
	}
	o, code := s.inv.Store.(equipment.PPPCatalogStore).PPPCatalogObservation(ctx, company, d.ID, current.Current.ID)
	if code != OK {
		return nil, source, code
	}
	MarkBlocked(o.Rows, catalog)
	clients := sessionClients(catalog)
	source.ReadAt = o.Provenance.Ended
	source.Fresh = pppSourceFresh(o.Provenance.Ended, now)
	entries := make([]equipment.PPPEntry, 0, len(o.Rows))
	for _, row := range o.Rows {
		rowCopy := row
		rowCopy.Client = clients[row.Login]
		e := equipment.PPPEntry{ID: rowCopy.ID, Kind: "session", Name: rowCopy.Login, DeviceID: d.ID, Concentrator: name,
			At: o.Provenance.Ended, ObservationID: o.ID, State: rowCopy.State, Blocked: rowCopy.Blocked,
			Session: &rowCopy, Client: rowCopy.Client}
		if rowCopy.Context != nil {
			e.Profile = rowCopy.Context.Profile
			e.Service = rowCopy.Context.Service
			e.Interface = rowCopy.Context.Interface
			e.VLAN = rowCopy.Context.VLAN
		}
		entries = append(entries, e)
	}
	return entries, source, OK
}

func sessionClients(catalog []equipment.PPPEntry) map[string]string {
	clients := make(map[string]string)
	for _, entry := range catalog {
		if entry.Kind != "secret" {
			continue
		}
		// ignored: Only presence matters, including a uniquely empty client label.
		if _, found := clients[entry.Name]; found {
			clients[entry.Name] = ""
		} else {
			clients[entry.Name] = entry.Client
		}
	}
	return clients
}

func applyServerDrop(e *equipment.PPPEntry) {
	if e.Kind != "server" || e.Peak == nil || *e.Peak <= 0 {
		return
	}
	drop := 100 * float64(*e.Peak-e.Online) / float64(*e.Peak)
	if drop < 0 {
		drop = 0
	}
	e.Drop = &drop
}
