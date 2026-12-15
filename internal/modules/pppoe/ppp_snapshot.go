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
	inventory, code := s.catalogDeviceDirectory(ctx, company)
	if code != OK {
		return nil, code
	}
	names := equipment.DisplayNames(inventory)
	devices := pppDevices(inventory, in.DeviceID)
	v.CatalogDates, v.CatalogLimited = dates, limited
	if in.PPPQuery != nil && in.PPPQuery.Screen == "l2tp" {
		v.Sources, code = s.pppCatalogSources(ctx, company, devices, names)
		return pppL2TPCatalog(entries, devices, names), code
	}
	filtered := entries[:0]
	catalogByDevice := map[string]sessionCatalog{}
	// A completed read can contain zero entries. Missing sources remain unknown.
	for id, at := range dates {
		catalogByDevice[id] = sessionCatalog{complete: !limited && at != ""}
	}
	for _, e := range entries {
		if devices[e.DeviceID].ID != "" {
			e.Concentrator = names[e.DeviceID]
			filtered = append(filtered, e)
			cat := catalogByDevice[e.DeviceID]
			cat.entries = append(cat.entries, e)
			cat.complete = !limited
			catalogByDevice[e.DeviceID] = cat
		}
	}
	removals, code := store.ReadPPPRemovals(ctx, company, in.DeviceID)
	if code != OK {
		return nil, code
	}
	removed := filterPPPRemovals(removals, devices, names)
	sessions, code := s.collectPPPSessions(ctx, company, devices, names, catalogByDevice, in)
	if code != OK {
		return nil, code
	}
	if in.PPPQuery == nil || in.PPPQuery.Screen != "sessions" {
		EnrichPPPEntries(filtered, sessions.all)
	}
	if code := s.enrichPPPRead(ctx, company, filtered, sessions, names, in.PPPQuery); code != OK {
		return nil, code
	}
	v.Sources = sessions.sources
	return pppSnapshotEntries(in.PPPQuery, filtered, removed, sessions), OK
}

func (s *Service) catalogDeviceDirectory(ctx context.Context, company string) ([]Device, Code) {
	if store, ok := s.inv.Store.(interface {
		ReadPPPCatalogDevices(context.Context, string) ([]Device, Code)
	}); ok {
		return store.ReadPPPCatalogDevices(ctx, company)
	}
	state, code := s.inv.Store.ReadEquipment(ctx, company)
	return state.Devices, code
}

func pppL2TPCatalog(entries []equipment.PPPEntry, devices map[string]Device, names map[string]string) []equipment.PPPEntry {
	var selected []equipment.PPPEntry
	for _, entry := range entries {
		if devices[entry.DeviceID].ID == "" {
			continue
		}
		if entry.Kind == "secret" && entry.Service == "l2tp" {
			entry.Kind = "l2tp"
			entry.Blocked = false
		}
		if entry.Kind == "l2tp" {
			entry.Concentrator = names[entry.DeviceID]
			selected = append(selected, entry)
		}
	}
	return selected
}

func (s *Service) pppCatalogSources(
	ctx context.Context, company string, devices map[string]Device, names map[string]string,
) ([]equipment.PPPSource, Code) {
	ordered := sortedPPPDevices(devices, names)
	sources := make([]equipment.PPPSource, 0, len(ordered))
	now := s.pppCatalogNow()
	store := s.inv.Store.(PPStore)
	for _, device := range ordered {
		current, code := store.PPCurrent(ctx, company, device.ID)
		if code != OK {
			return nil, code
		}
		source := equipment.PPPSource{DeviceID: device.ID, Name: names[device.ID]}
		if current.Current != nil {
			source.ReadAt = current.Current.Provenance.Ended
			source.Fresh = pppSourceFresh(source.ReadAt, now)
		}
		if includePPPSource(device, source) {
			sources = append(sources, source)
		}
	}
	return sources, OK
}

func includePPPSource(device Device, source equipment.PPPSource) bool {
	return equipment.CollectionActive(device) || (device.TrashedAt == "" && source.ReadAt != "")
}

func (s *Service) pppCatalogNow() time.Time {
	if s.inv.Now != nil {
		return s.inv.Now()
	}
	return time.Now()
}

func pppSnapshotEntries(
	query *equipment.PPPQuery, catalog, removed []equipment.PPPEntry, sessions pppSessionSnapshot,
) []equipment.PPPEntry {
	if query == nil {
		return append(catalog, sessions.all...)
	}
	switch query.Screen {
	case "sessions":
		return visiblePPPSessions(sessions)
	case "secrets", "removed":
		return append(catalog, removed...)
	default:
		return catalog
	}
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

type sessionCatalog struct {
	entries  []equipment.PPPEntry
	complete bool
}
type pppSessionSnapshot struct {
	all          []equipment.PPPEntry
	fresh        map[string]bool
	sources      []equipment.PPPSource
	observations map[string]*equipment.PPObservation
}

func (s *Service) collectPPPSessions(
	ctx context.Context, company string, devices map[string]Device,
	names map[string]string, catalogByDevice map[string]sessionCatalog, in PPInput,
) (pppSessionSnapshot, Code) {
	now := s.pppCatalogNow()
	freshOnly := in.PPPQuery != nil && in.PPPQuery.Screen == "sessions"
	ordered := sortedPPPDevices(devices, names)
	snapshot := pppSessionSnapshot{
		all:          make([]equipment.PPPEntry, 0, pppSessionCapacity(ordered)),
		fresh:        make(map[string]bool, len(ordered)),
		sources:      make([]equipment.PPPSource, 0, len(ordered)),
		observations: make(map[string]*equipment.PPObservation, len(ordered)),
	}
	for _, d := range ordered {
		rows, source, observation, c := s.pppDeviceSessions(ctx, company, d, names[d.ID], catalogByDevice[d.ID], now)
		if c != OK {
			return pppSessionSnapshot{}, c
		}
		if includePPPSource(d, source) {
			snapshot.sources = append(snapshot.sources, source)
		}
		snapshot.all = append(snapshot.all, rows...)
		if len(rows) > 0 {
			snapshot.observations[d.ID] = observation
		}
		if freshOnly && source.Fresh {
			snapshot.fresh[d.ID] = true
		}
	}
	return snapshot, OK
}

func visiblePPPSessions(snapshot pppSessionSnapshot) []equipment.PPPEntry {
	visible := snapshot.all[:0]
	for i := range snapshot.all {
		if snapshot.fresh[snapshot.all[i].DeviceID] {
			visible = append(visible, snapshot.all[i])
		}
	}
	return visible
}

func pppSessionCapacity(devices []Device) int {
	n := 0
	for _, device := range devices {
		if pp := device.PPPoE; pp != nil {
			online := min(max(0, pp.Online), equipment.PPMaxRows)
			offline := min(max(0, pp.Offline), equipment.PPMaxRows)
			n += min(online+offline, equipment.PPMaxRows)
		}
	}
	// Bound the up-front allocation while allowing the slice to grow with actual rows.
	return min(n, 8*equipment.PPMaxRows)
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
	ctx context.Context, company string, d Device, name string, catalog sessionCatalog, now time.Time,
) ([]equipment.PPPEntry, equipment.PPPSource, *equipment.PPObservation, Code) {
	source := equipment.PPPSource{DeviceID: d.ID, Name: name}
	o, code := s.inv.Store.(equipment.PPPCatalogStore).PPPCatalogObservation(ctx, company, d.ID, "")
	if code != OK || o == nil {
		return nil, source, nil, code
	}
	MarkBlocked(o.Rows, catalog.entries)
	if catalog.complete {
		applyCatalogProfiles(o.Rows, catalog.entries)
	} else {
		clients := sessionClients(catalog.entries)
		for i := range o.Rows {
			o.Rows[i].Client = clients[o.Rows[i].Login]
		}
	}
	source.ReadAt = o.Provenance.Ended
	source.Fresh = pppSourceFresh(o.Provenance.Ended, now)
	entries := make([]equipment.PPPEntry, 0, len(o.Rows))
	for i := range o.Rows {
		row := &o.Rows[i]
		e := equipment.PPPEntry{ID: row.ID, Kind: "session", Name: row.Login, DeviceID: d.ID, Concentrator: name,
			At: o.Provenance.Ended, ObservationID: o.ID, State: row.State, Blocked: row.Blocked,
			Session: row, Client: row.Client}
		if row.Context != nil {
			e.Profile = row.Context.Profile
			e.Service = row.Context.Service
			e.Interface = row.Context.Interface
			e.VLAN = row.Context.VLAN
		}
		if e.Profile == "" {
			e.Profile = row.CatalogProfile
		}
		entries = append(entries, e)
	}
	return entries, source, o, OK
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
