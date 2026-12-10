package radio

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"strings"
)

func CollectionActive(d Device) bool { return equipment.CollectionActive(d) }

func (s *Service) enrichRadioDeviceView(ctx context.Context, q Command, in RadioInput, v *RadioView) Code {
	deviceID := in.DeviceID
	if v.Reading != nil {
		deviceID = v.Reading.DeviceID
	}
	if deviceID == "" || (v.Reading == nil && q.Op != "radio.current") {
		return OK
	}
	lookup, ok := s.Store.(equipment.RadioDeviceLinkStore)
	if !ok {
		v.Reading = readingWithRadioLinks(v.Reading, nil, nil)
		return OK
	}
	links, c := lookup.RadioDeviceLinks(ctx, q.Scope.Profile, deviceID)
	if c != OK {
		return c
	}
	state, c := s.Store.ReadEquipment(ctx, q.Scope.Profile)
	if c != OK {
		return c
	}
	if d := device(&state, deviceID); d != nil && d.Role == RoleAP {
		v.APConcentrators = observedAPConcentrators(deviceID, links, state.Devices)
	}
	if c = s.enrichAPInventoryView(ctx, q, deviceID, &state, v); c != OK {
		return c
	}
	v.Reading = readingWithRadioLinks(v.Reading, links, state.Devices)
	s.markMountingCPEs(v.Reading, q.Scope.Profile)
	if c = s.attachRadioClientSessions(ctx, q.Scope.Profile, v.Reading); c != OK {
		return c
	}
	if v.Link == nil {
		v.Link = uniqueCPELink(deviceID, links, state.Devices)
	}
	return OK
}

func observedAPConcentrators(ap string, links []RadioLink, devices []Device) []equipment.APConcentrator {
	activeCPEs := make(map[string]bool)
	for _, d := range devices {
		if equipment.CollectionActive(d) && d.Role == RoleCPE {
			activeCPEs[d.ID] = true
		}
	}
	counts := make(map[string]int)
	for _, link := range links {
		if link.AP == ap && link.Scope == PPScope && link.Login != "" && confirmedLocalLink(link) && activeCPEs[link.CPE] {
			counts[link.Concentrator]++
		}
	}
	var observed []equipment.APConcentrator
	for _, d := range devices {
		if equipment.CollectionActive(d) && d.Role == RoleConcentrator && counts[d.ID] > 0 {
			observed = append(observed, equipment.APConcentrator{ID: d.ID, Name: d.Name, Links: counts[d.ID]})
		}
	}
	return observed
}

func (s *Service) enrichAPInventoryView(ctx context.Context, q Command, id string, state *State, v *RadioView) Code {
	d := device(state, id)
	if q.Op != "radio.current" || d == nil || d.Role != RoleAP {
		return OK
	}
	bindings, code := s.apInterfaceBindings(ctx, q.Scope.Profile, id)
	if code != OK {
		return code
	}
	v.InterfaceAPs = bindings
	if cr := credential(state, d.CredentialID); cr != nil {
		v.APCode = s.apRegistrationMode(q.Scope.Profile, *d, cr.Metadata.Revision)
	}
	store, ok := s.Store.(equipment.APMapStore)
	if ok && equipment.FreshAPRegistration(v.Reading, s.Now()) {
		v.APMap, code = store.APMapDivergence(ctx, q.Scope.Profile, id)
	}
	return code
}

func (s *Service) attachRadioClientSessions(ctx context.Context, profile string, reading *RadioReading) Code {
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok || reading == nil || reading.Scope == "link-tick" || reading.Perspective == "CPE" || len(reading.Clients) == 0 {
		return OK
	}
	sessions, code := store.EnlaceSessions(ctx, profile)
	if code != OK {
		return code
	}
	byMAC := make(map[string][]equipment.EnlaceSession)
	for _, session := range sessions {
		if mac, valid := RadioMAC(session.Row.Caller); valid {
			byMAC[mac] = append(byMAC[mac], session)
		}
	}
	for i := range reading.Clients {
		client := &reading.Clients[i]
		mac, valid := RadioMAC(client.MAC)
		if !valid {
			continue
		}
		client.Session = nil
		if client.CPE == "" {
			client.Login = ""
		}
		if session, found := equipment.LoginByCaller(mac, byMAC[mac]); found {
			client.Login = session.Row.Login
			client.Session = &equipment.RadioClientSession{
				Concentrator: session.Concentrator, Observation: session.Observation,
				Row: session.Row.ID, Client: session.Row.Client, Address: session.Row.Address,
			}
		}
	}
	return OK
}

func readingWithRadioLinks(reading *RadioReading, links []RadioLink, devices []Device) *RadioReading {
	if reading == nil {
		return nil
	}
	copy := *reading
	copy.Clients = append([]RadioClient{}, reading.Clients...)
	for i := range copy.Clients {
		client := &copy.Clients[i]
		client.CPE, client.CPEModel = "", ""
		matches := map[string]bool{}
		for _, link := range links {
			if confirmedRadioClientLink(copy.DeviceID, *client, link, devices) {
				matches[link.CPE] = true
			}
		}
		if len(matches) == 1 {
			for id := range matches {
				client.CPE = id
				for _, link := range links {
					if link.CPE == id {
						client.Login = link.Login
					}
				}
				assignRadioClientModel(client, devices, id)
			}
		}
	}
	return &copy
}

func assignRadioClientModel(client *RadioClient, devices []Device, id string) {
	for _, d := range devices {
		if d.ID == id {
			client.CPEModel = equipment.DeviceModelLabel(d)
			if d.CPELogin != nil {
				client.Origin = d.CPELogin.Origin
			}
			return
		}
	}
}

func confirmedRadioClientLink(ap string, client RadioClient, link RadioLink, devices []Device) bool {
	mac, valid := RadioMAC(client.MAC)
	bssid, bssidValid := RadioMAC(client.BSSID)
	return valid && bssidValid && link.AP == ap && link.MAC == mac && link.BSSID == bssid &&
		link.Interface == client.Interface && confirmedLocalLink(link) && hasRadioCPE(devices, link.CPE)
}
func confirmedLocalLink(link RadioLink) bool {
	return link.At != "" && (link.Origin == "manual" || link.Origin == "sugerido-confirmado" ||
		link.Origin == "enlace" || link.Origin == LinkOriginMAC)
}
func hasRadioCPE(devices []Device, id string) bool {
	for _, device := range devices {
		if device.ID == id && device.Role == RoleCPE {
			return true
		}
	}
	return false
}
func uniqueCPELink(device string, links []RadioLink, devices []Device) *RadioLink {
	var found *RadioLink
	for _, link := range links {
		if link.CPE != device || !confirmedLocalLink(link) || !hasRadioCPE(devices, device) {
			continue
		}
		if found != nil {
			return nil
		}
		copy := link
		found = &copy
	}
	return found
}

func (s *Service) markMountingCPEs(reading *RadioReading, profile string) {
	if reading == nil {
		return
	}
	s.enlaceMu.Lock()
	defer s.enlaceMu.Unlock()
	for key, v := range s.enlaceViews {
		if !strings.HasPrefix(key, profile+"|") {
			continue
		}
		if v.State != "mounting" {
			continue
		}
		linked := false
		for _, ap := range v.APs {
			if ap == reading.DeviceID {
				linked = true
			}
		}
		if !linked {
			continue
		}
		mac, valid := RadioMAC(v.MAC)
		if !valid {
			continue
		}
		for i := range reading.Clients {
			client := &reading.Clients[i]
			observed, valid := RadioMAC(client.MAC)
			if valid && observed == mac && client.CPE == "" {
				client.Creating, client.Login = true, v.Login
			}
		}
	}
}

func (s *Service) apInterfaceBindings(ctx context.Context, profile, ap string) ([]equipment.InterfaceAPs, Code) {
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok {
		return nil, OK
	}
	bindings, code := store.InterfaceAPs(ctx, profile)
	selected := make([]equipment.InterfaceAPs, 0)
	for _, b := range bindings {
		for _, id := range b.APs {
			if id == ap {
				b.APs = []string{ap}
				selected = append(selected, b)
				break
			}
		}
	}
	return selected, code
}
