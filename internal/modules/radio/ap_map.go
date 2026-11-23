package radio

import (
	"context"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func (s *Service) recordAPMapDivergences(ctx context.Context, profile string, revision uint64,
	bindings []equipment.InterfaceAPs, sessions []equipment.EnlaceSession,
) {
	store, ok := s.Store.(RadioStore)
	mapping, canSave := s.Store.(equipment.APMapStore)
	if !ok || !canSave || revision == 0 {
		return
	}
	byCaller := make(map[string][]equipment.EnlaceSession)
	for _, session := range sessions {
		if caller, valid := RadioMAC(session.Row.Caller); valid {
			byCaller[caller] = append(byCaller[caller], session)
		}
	}
	byAP := make(map[string][]equipment.InterfaceAPs)
	for _, binding := range bindings {
		for _, ap := range binding.APs {
			byAP[ap] = append(byAP[ap], binding)
		}
	}
	maps := make(map[string]equipment.APMapDivergence)
	for ap, assigned := range byAP {
		if len(assigned) != 1 {
			continue
		}
		// ignored: this check only uses the current Registration and the mapped interface.
		r, _, code := store.RadioCurrent(ctx, profile, ap)
		if code != OK || !equipment.FreshAPRegistration(r, s.Now()) {
			continue
		}
		if divergence, found := detectAPMapDivergence(ap, assigned[0], r.Clients, byCaller); found {
			divergence.Revision = revision
			divergence.ProofAt = equipment.APRegistrationAt(r)
			maps[ap] = divergence
		}
	}
	// ignored: correction checks the current revision and requires a stored divergence.
	_ = mapping.SaveAPMapDivergences(ctx, profile, revision, maps)
}

func detectAPMapDivergence(ap string, binding equipment.InterfaceAPs, clients []RadioClient,
	byCaller map[string][]equipment.EnlaceSession,
) (equipment.APMapDivergence, bool) {
	counts := make(map[string]int)
	stations := make(map[string]bool)
	for _, client := range clients {
		caller, valid := RadioMAC(client.MAC)
		if !valid || stations[caller] {
			continue
		}
		stations[caller] = true
		session, found := equipment.LoginByCaller(caller, byCaller[caller])
		if found && session.Concentrator == binding.Concentrator {
			counts[enlaceInterface(session.Row)]++
		}
	}
	for iface, count := range counts {
		if iface != "" && iface != binding.Interface && count >= 3 && count > len(stations)/2 {
			move := equipment.InterfaceAPMove{AP: ap, Concentrator: binding.Concentrator, From: binding.Interface, To: iface}
			return equipment.APMapDivergence{InterfaceAPMove: move, Matching: count, Total: len(stations)}, true
		}
	}
	return equipment.APMapDivergence{}, false
}

func (s *Service) correctAPMap(ctx context.Context, q Command, move equipment.InterfaceAPMove) Code {
	if !access.ValidCompanyID(move.AP) || !access.ValidCompanyID(move.Concentrator) || !access.ValidCompanyID(move.Operation) ||
		move.Revision == 0 || move.From == move.To || !ValidText(move.From, 80) || !ValidText(move.To, 80) {
		return Invalid
	}
	store, ok := s.Store.(equipment.APMapStore)
	if !ok {
		return Unavailable
	}
	code := store.CorrectInterfaceAP(ctx, q.Scope.Profile, move)
	if code == OK {
		s.enlaceMu.Lock()
		s.enlaceViews = map[string]equipment.EnlaceView{}
		s.enlaceChoice = map[string]string{}
		s.enlaceMu.Unlock()
	}
	return code
}
