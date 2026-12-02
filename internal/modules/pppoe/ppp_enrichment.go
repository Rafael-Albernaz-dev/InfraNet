package pppoe

import "infradesktop/internal/modules/equipment"

type pppSecretMatch struct {
	client string
	count  int
}

type pppIndex struct {
	secrets       map[string]pppSecretMatch
	registrations map[string]int
	online        map[string]int
	vlans         map[string]*int
	sessions      map[string]*equipment.PPPEntry
}

func entryKey(device, name string) string { return device + "\x00" + name }
func indexPPP(catalog, sessions []equipment.PPPEntry) pppIndex {
	idx := pppIndex{
		secrets: make(map[string]pppSecretMatch), registrations: make(map[string]int),
		online: make(map[string]int), vlans: make(map[string]*int),
		sessions: make(map[string]*equipment.PPPEntry, len(sessions)),
	}
	for _, e := range catalog {
		if e.Kind == "secret" {
			key := entryKey(e.DeviceID, e.Name)
			secret := idx.secrets[key]
			secret.client = e.Client
			secret.count++
			idx.secrets[key] = secret
			idx.registrations[entryKey(e.DeviceID, e.Profile)]++
		}
		if e.Kind == "vlan" {
			idx.vlans[entryKey(e.DeviceID, e.Name)] = e.VLAN
		}
	}
	for i := range sessions {
		e := &sessions[i]
		idx.sessions[entryKey(e.DeviceID, e.Name)] = e
		if e.State != "OFFLINE" {
			idx.online[entryKey(e.DeviceID, e.Profile)]++
			idx.online[entryKey(e.DeviceID, e.Interface+"\x00"+e.Service)]++
		}
	}
	return idx
}

// EnrichPPPEntries joins only within one concentrator and preserves ambiguous secret names.
func EnrichPPPEntries(catalog, sessions []equipment.PPPEntry) {
	idx := indexPPP(catalog, sessions)
	for i := range sessions {
		e := &sessions[i]
		secret := idx.secrets[entryKey(e.DeviceID, e.Name)]
		if secret.count == 1 {
			e.Client = secret.client
			e.Session.Client = e.Client
		}
	}
	for i := range catalog {
		enrichPPPEntry(&catalog[i], idx)
	}
}
func enrichPPPEntry(e *equipment.PPPEntry, idx pppIndex) {
	key := entryKey(e.DeviceID, e.Name)
	switch e.Kind {
	case "secret":
		if e.Service == "l2tp" {
			e.Kind = "l2tp"
			e.Blocked = false
			return
		}
		if s, ok := idx.sessions[key]; ok {
			e.State = s.State
			e.Session = s.Session
			e.ObservationID = s.ObservationID
			e.Blocked = s.Blocked
			return
		}
		e.State = ""
		e.Blocked = BlockedSecret(*e)
	case "profile":
		e.Registrations = idx.registrations[key]
		e.Online = idx.online[key]
	case "server":
		e.VLAN = idx.vlans[entryKey(e.DeviceID, e.Interface)]
		e.Online = idx.online[entryKey(e.DeviceID, e.Interface+"\x00"+e.Service)]
	}
}
