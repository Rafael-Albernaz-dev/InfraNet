package radio

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"strings"
	"sync"
	"time"
)

type enlaceAPCache struct {
	seen  APSeen
	stamp string
	at    time.Time
}
type enlaceWork struct {
	session equipment.EnlaceSession
	seen    []APSeen
	link    *RadioLink
}

func enlaceKey(profile, concentrator, login string) string {
	return profile + "|" + concentrator + "|" + login
}

// RunEnlace is daemon-only; IPC cannot supply the active-company guard.
func (s *Service) RunEnlace(ctx context.Context, active func() (string, bool)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			profile, ok := active()
			if !ok {
				continue
			}
			guard := func() bool { current, ok := active(); return ok && current == profile && ctx.Err() == nil }
			s.EnlaceRound(ctx, profile, guard)
		}
	}
}
func (s *Service) EnlaceRound(ctx context.Context, profile string, active func() bool) {
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok || !active() {
		return
	}
	var revision uint64
	if maps, ok := s.Store.(equipment.APMapStore); ok {
		// ignored: failure to read the optional map revision must not stop Enlace.
		revision, _ = maps.InterfaceAPRevision(ctx, profile)
	}
	bindings, code := store.InterfaceAPs(ctx, profile)
	if code != OK {
		return
	}
	sessions, code := store.EnlaceSessions(ctx, profile)
	if code != OK {
		return
	}
	s.pruneEnlaceViews(profile, sessions)
	if code = s.FollowEnlaceSessions(ctx, profile, sessions); code != OK {
		return
	}
	if code = s.resolveEnlaceSessions(ctx, profile, sessions); code != OK {
		return
	}
	s.recordAPMapDivergences(ctx, profile, revision, bindings, sessions)
	work := s.enlaceWork(ctx, profile, sessions, bindings, active)
	var mu sync.Mutex
	var workers sync.WaitGroup
	for i := 0; i < 4; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for active() {
				mu.Lock()
				next, ok := s.nextEnlaceWork(profile, &work)
				mu.Unlock()
				if !ok {
					return
				}
				s.mountEnlace(ctx, profile, next, active)
			}
		}()
	}
	workers.Wait()
}
func (s *Service) nextEnlaceWork(profile string, work *[]enlaceWork) (enlaceWork, bool) {
	if len(*work) == 0 {
		return enlaceWork{}, false
	}
	s.enlaceMu.Lock()
	priority := s.enlacePriority
	s.enlaceMu.Unlock()
	index := 0
	for i, w := range *work {
		if enlaceKey(profile, w.session.Concentrator, w.session.Row.Login) == priority {
			index = i
			break
		}
	}
	next := (*work)[index]
	*work = append((*work)[:index], (*work)[index+1:]...)
	return next, true
}
func (s *Service) enlaceWork(ctx context.Context, profile string, sessions []equipment.EnlaceSession,
	bindings []equipment.InterfaceAPs, active func() bool) []enlaceWork {
	by := map[string][]string{}
	for _, b := range bindings {
		by[b.Concentrator+"|"+b.Interface] = b.APs
	}
	links, code := s.enlaceLinks(ctx, profile, sessions)
	if code != OK {
		return nil
	}
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return nil
	}
	devices, revisions := enlaceDeviceDirectories(state)
	blocks, code := s.enlaceLinkBlocks(ctx, profile)
	if code != OK {
		return nil
	}
	cache := map[string]APSeen{}
	suggestions := newEnlaceSuggestions(bindings)
	work := []enlaceWork{}
	for _, session := range sessions {
		key := enlaceKey(profile, session.Concentrator, session.Row.Login)
		link, exists := links[key]
		if exists && needsCPEIdentityReview(devices[link.CPE], link, session.Row, s.Now()) {
			saved := link
			work = append(work, enlaceWork{session: session, link: &saved})
			continue
		}
		if session.Row.State != "ONLINE" || session.Row.Duplicates > 1 {
			continue
		}
		aps := by[session.Concentrator+"|"+enlaceInterface(session.Row)]
		if exists && currentEnlaceAssociation(link, session.Row, aps) {
			if s.enlaceRondaDeferred(profile, session, link, devices[link.CPE], revisions) {
				continue
			}
			saved := link
			work = append(work, enlaceWork{session: session, link: &saved})
			continue
		}
		if !s.canPrepareEnlace(key, session, aps, blockedEnlaceTarget(blocks, session, state.Devices)) {
			s.suggestSessionAP(ctx, profile, session, suggestions, active)
			continue
		}
		w, ready := s.prepareEnlaceWork(ctx, profile, session, aps, cache, active)
		if !ready {
			return nil
		}

		work = append(work, w)
	}
	return work
}

func (s *Service) canPrepareEnlace(key string, session equipment.EnlaceSession, aps []string, blocked bool) bool {
	if blocked {
		s.setEnlaceView(key, equipment.EnlaceView{State: "failed", Reason: string(RadioCodeLinkUnconfirmed),
			Login: session.Row.Login, Address: session.Row.Address, MAC: session.Row.Caller,
			Interface: enlaceInterface(session.Row), APs: aps})
	}
	return !blocked && len(aps) > 0
}

func (s *Service) enlaceLinkBlocks(ctx context.Context, profile string) ([]equipment.LinkBlock, Code) {
	if store, ok := s.Store.(equipment.CPELinkStore); ok {
		return store.CPELinkBlocks(ctx, profile)
	}
	return nil, OK
}

func blockedEnlaceTarget(blocks []equipment.LinkBlock, session equipment.EnlaceSession, devices []Device) bool {
	if len(blocks) == 0 {
		return false
	}
	for _, d := range devices {
		if d.Role == RoleCPE && d.Address == session.Row.Address &&
			equipment.LinkBlocked(blocks, session.Concentrator, session.Row.Login, d.ID) {
			return true
		}
	}
	return false
}

func enlaceDeviceDirectories(state State) (map[string]Device, map[string]uint64) {
	devices := map[string]Device{}
	for _, d := range state.Devices {
		devices[d.ID] = d
	}
	revisions := map[string]uint64{}
	for _, cr := range state.Credentials {
		revisions[cr.Metadata.ID] = cr.Metadata.Revision
	}
	return devices, revisions
}

func (s *Service) enlaceRondaDeferred(profile string, session equipment.EnlaceSession, link RadioLink,
	d Device, revisions map[string]uint64,
) bool {
	last := time.Time{}
	if d.LastAttempt != nil {
		// ignored: an invalid date is due immediately.
		last, _ = time.Parse(time.RFC3339Nano, d.LastAttempt.At)
	}
	if d.CPELogin != nil && enlaceContactDue(d, revisions[d.CredentialID], last, s.Now()) {
		return false
	}
	view := equipment.EnlaceView{State: "ready", Stage: 5, MAC: session.Row.Caller,
		Interface: enlaceInterface(session.Row), Login: session.Row.Login,
		Address: session.Row.Address, Link: &link, APs: []string{link.AP}}
	if d.LastAttempt != nil && d.LastAttempt.Code != OK {
		view.State, view.Reason = "failed", string(d.LastAttempt.Code)
	}
	s.setEnlaceView(enlaceKey(profile, session.Concentrator, session.Row.Login), view)
	return true
}

func currentEnlaceAssociation(link RadioLink, row PPRow, aps []string) bool {
	if link.Origin != "enlace" {
		return true
	}
	mac, valid := RadioMAC(row.Caller)
	if !valid || mac != link.MAC {
		return false
	}
	for _, ap := range aps {
		if ap == link.AP {
			return true
		}
	}
	return false
}
func enlaceChoiceKey(key, caller string) string {
	mac, valid := RadioMAC(caller)
	if !valid {
		return key + "|invalid"
	}
	return key + "|" + mac
}

func (s *Service) pruneEnlaceViews(profile string, sessions []equipment.EnlaceSession) {
	present := map[string]bool{}
	for _, session := range sessions {
		present[enlaceKey(profile, session.Concentrator, session.Row.Login)] = true
	}
	s.enlaceMu.Lock()
	defer s.enlaceMu.Unlock()
	for key := range s.enlaceViews {
		if !present[key] {
			delete(s.enlaceViews, key)
		}
	}
	for key := range s.enlaceCache {
		if !strings.HasPrefix(key, profile+"|") {
			delete(s.enlaceCache, key)
		}
	}
}

func (s *Service) prepareEnlaceWork(ctx context.Context, profile string, session equipment.EnlaceSession,
	aps []string, cache map[string]APSeen, active func() bool,
) (enlaceWork, bool) {
	w := enlaceWork{session: session}
	s.setEnlaceView(enlaceKey(profile, session.Concentrator, session.Row.Login), equipment.EnlaceView{
		State: "mounting", Stage: 0, MAC: session.Row.Caller,
		Interface: enlaceInterface(session.Row), Login: session.Row.Login, Address: session.Row.Address, APs: aps})
	for _, ap := range aps {
		if !active() {
			return enlaceWork{}, false
		}
		// ignored: only membership is used.
		if _, exists := cache[ap]; !exists {
			reading := func() {
				s.setEnlaceView(enlaceKey(profile, session.Concentrator, session.Row.Login), equipment.EnlaceView{
					State: "mounting", Stage: 1, MAC: session.Row.Caller, Interface: enlaceInterface(session.Row),
					Login: session.Row.Login, Address: session.Row.Address, APs: aps})
			}
			cache[ap] = s.enlaceAP(ctx, profile, ap, active, reading)
		}
		w.seen = append(w.seen, cache[ap])
	}
	return w, true
}
