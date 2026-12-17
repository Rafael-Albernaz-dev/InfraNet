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
	inventory *State
	blocks    []equipment.LinkBlock
	session   equipment.EnlaceSession
	seen      []APSeen
	link      *RadioLink
	mac       *enlaceMACReadings
}

func enlaceKey(profile, concentrator, login string) string {
	return profile + "|" + concentrator + "|" + login
}

type pppoeSessionSeqStore interface {
	PPPoESessionsModSeq(string) uint64
}

type enlaceIdleState struct {
	profile    string
	mapRev     uint64
	equipSeq   uint64
	sessionSeq uint64
	nextCheck  time.Time
}

// RunEnlace is daemon-only; IPC cannot supply the active-company guard.
func (s *Service) RunEnlace(ctx context.Context, active func() (string, bool)) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var idle enlaceIdleState
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			profile, ok := active()
			if !ok {
				continue
			}
			s.runEnlaceTick(ctx, profile, active, &idle)
		}
	}
}

func (idle enlaceIdleState) shouldSkip(profile string, mapRev, equipSeq, sessionSeq uint64, now time.Time) bool {
	return idle.profile == profile && idle.mapRev == mapRev &&
		idle.equipSeq == equipSeq && idle.sessionSeq == sessionSeq &&
		now.Before(idle.nextCheck)
}

func (s *Service) runEnlaceTick(ctx context.Context, profile string, active func() (string, bool), idle *enlaceIdleState) {
	var mapRev, equipSeq, sessionSeq uint64
	mapKnown := true
	if maps, ok := s.Store.(equipment.APMapStore); ok {
		var code Code
		mapRev, code = maps.InterfaceAPRevision(ctx, profile)
		mapKnown = code == OK
	}
	seqStore, hasEquipSeq := s.Store.(equipmentSeqStore)
	if hasEquipSeq {
		equipSeq = seqStore.EquipmentModSeq(profile)
	}
	sessStore, hasSessionSeq := s.Store.(pppoeSessionSeqStore)
	if hasSessionSeq {
		sessionSeq = sessStore.PPPoESessionsModSeq(profile)
	}
	now := s.Now()
	canIdle := hasEquipSeq && hasSessionSeq && mapKnown
	if canIdle && idle.shouldSkip(profile, mapRev, equipSeq, sessionSeq, now) {
		return
	}
	guard := func() bool { current, ok := active(); return ok && current == profile && ctx.Err() == nil }
	didWork, code := s.enlaceRoundWithResult(ctx, profile, guard)
	if !didWork && code == OK && canIdle {
		*idle = enlaceIdleState{
			profile: profile, mapRev: mapRev, equipSeq: equipSeq,
			sessionSeq: sessionSeq, nextCheck: now.Add(time.Minute),
		}
		return
	}
	idle.nextCheck = time.Time{}
}

func (s *Service) EnlaceRound(ctx context.Context, profile string, active func() bool) {
	// An explicit round has no idle timer to update.
	s.enlaceRoundWithResult(ctx, profile, active)
}

func (s *Service) enlaceRoundWithResult(ctx context.Context, profile string, active func() bool) (bool, Code) {
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok {
		return false, Unavailable
	}
	if !active() {
		return false, Changed
	}
	var revision uint64
	if maps, ok := s.Store.(equipment.APMapStore); ok {
		// ignored: failure to read the optional map revision must not stop Enlace.
		revision, _ = maps.InterfaceAPRevision(ctx, profile)
	}
	bindings, code := store.InterfaceAPs(ctx, profile)
	if code != OK {
		return false, code
	}
	sessions, code := store.EnlaceSessions(ctx, profile)
	if code != OK {
		return false, code
	}
	s.pruneEnlaceViews(profile, sessions)
	if code = s.resolveEnlaceSessions(ctx, profile, sessions); code != OK {
		return false, code
	}
	s.recordAPMapDivergences(ctx, profile, revision, bindings, sessions)
	if len(sessions) == 0 && len(bindings) == 0 {
		return false, OK
	}
	work, code := s.enlaceWork(ctx, profile, sessions, bindings, active)
	if code != OK || len(work) == 0 {
		return false, code
	}
	s.runEnlaceWork(ctx, profile, work, active)
	return true, OK
}

func (s *Service) runEnlaceWork(ctx context.Context, profile string, work []enlaceWork, active func() bool) {
	var mu sync.Mutex
	var workers sync.WaitGroup
	limit := min(4, len(work))
	for i := 0; i < limit; i++ {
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
	priority := s.enlacePriority[profile]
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
	bindings []equipment.InterfaceAPs, active func() bool) ([]enlaceWork, Code) {
	by := map[string][]string{}
	for _, b := range bindings {
		by[b.Concentrator+"|"+b.Interface] = b.APs
	}
	links, code := s.enlaceLinks(ctx, profile, sessions)
	if code != OK {
		return nil, code
	}
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return nil, code
	}
	if code = s.followEnlaceAddresses(ctx, profile, sessions, links, &state); code != OK {
		return nil, code
	}
	devices, revisions := enlaceDeviceDirectories(state)
	if active() {
		s.inheritLinkedCPEGroups(ctx, profile, links, devices)
	}
	blocks, code := s.enlaceLinkBlocks(ctx, profile)
	if code != OK {
		return nil, code
	}
	readings, code := s.macReadingsForRound(ctx, profile)
	if code != OK {
		return nil, code
	}
	plan := enlaceRoundPlan{
		interfaces: by, links: links, devices: devices, revisions: revisions, blocks: blocks, inventory: state.Devices,
		cache: map[string]APSeen{}, readings: readings,
	}
	s.saveVLANSuggestions(profile, enlaceVLANSuggestions(sessions, plan.readings, s.Now()), devices)
	var work []enlaceWork
	for _, session := range sessions {
		if !active() {
			return nil, Changed
		}
		if next, ready := s.enlaceWorkForSession(ctx, profile, session, plan, active); ready {
			next.inventory = &state
			next.blocks = blocks
			work = append(work, next)
		}
	}
	return work, OK
}

type enlaceRoundPlan struct {
	interfaces map[string][]string
	links      map[string]RadioLink
	devices    map[string]Device
	revisions  map[string]uint64
	blocks     []equipment.LinkBlock
	inventory  []Device
	cache      map[string]APSeen
	readings   enlaceMACReadings
}

func (s *Service) enlaceWorkForSession(ctx context.Context, profile string, session equipment.EnlaceSession,
	plan enlaceRoundPlan, active func() bool,
) (enlaceWork, bool) {
	row := session.Row
	key := enlaceKey(profile, session.Concentrator, row.Login)
	aps := plan.interfaces[session.Concentrator+"|"+enlaceInterface(row)]
	if link, exists := plan.links[key]; exists {
		next, handled := s.savedEnlaceWork(profile, session, link, aps, plan.devices[link.CPE], plan.revisions)
		if handled {
			return next, next.link != nil
		}
	}
	if row.State != "ONLINE" || row.Duplicates > 1 {
		return enlaceWork{}, false
	}
	if blockedEnlaceTarget(plan.blocks, session, plan.inventory) {
		s.setEnlaceView(key, equipment.EnlaceView{State: "failed", Reason: string(RadioCodeLinkUnconfirmed),
			Login: row.Login, Address: row.Address, MAC: row.Caller, Interface: enlaceInterface(row), APs: aps})
		return enlaceWork{}, false
	}
	if len(aps) == 0 {
		return s.prepareMACEnlaceWork(profile, session, plan.readings)
	}
	return s.prepareEnlaceWork(ctx, profile, session, aps, plan.cache, active)
}

func (s *Service) macReadingsForRound(ctx context.Context, profile string) (enlaceMACReadings, Code) {
	if ledger, ok := s.Store.(enlaceMACStore); ok {
		if code := ledger.PruneEnlaceMACAttempts(ctx, profile, s.Now()); code != OK {
			return enlaceMACReadings{}, code
		}
	}
	return s.loadEnlaceMACReadings(ctx, profile)
}

func (s *Service) savedEnlaceWork(profile string, session equipment.EnlaceSession, link RadioLink,
	aps []string, d Device, revisions map[string]uint64,
) (enlaceWork, bool) {
	row := session.Row
	if currentMACAssociation(link, row) && needsCPEIdentityReview(d, link, row, s.Now()) {
		return enlaceWork{session: session, link: &link}, true
	}
	if row.State != "ONLINE" || row.Duplicates > 1 || !CurrentEnlaceAssociation(link, row, aps) {
		return enlaceWork{}, false
	}
	if s.enlaceRondaDeferred(profile, session, link, d, revisions) {
		return enlaceWork{}, true
	}
	return enlaceWork{session: session, link: &link}, true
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

// CurrentEnlaceAssociation validates automatic links against current session evidence.
func CurrentEnlaceAssociation(link RadioLink, row PPRow, aps []string) bool {
	if !currentMACAssociation(link, row) {
		return false
	}
	if link.Origin != "enlace" {
		return true
	}
	if !equipment.AutoTrustConfirmed(row.Caller, link.MAC) {
		return false
	}
	for _, ap := range aps {
		if ap == link.AP {
			return true
		}
	}
	return false
}

func currentMACAssociation(link RadioLink, row PPRow) bool {
	if link.Origin == LinkOriginMAC {
		return row.State == "OFFLINE" || equipment.AutoTrustConfirmed(row.Caller, link.MAC)
	}
	return !changedAntenna(link, row)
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
		if strings.HasPrefix(key, profile+"|") && !present[key] {
			delete(s.enlaceViews, key)
		}
	}
	now := s.Now()
	for key, cached := range s.enlaceCache {
		if strings.HasPrefix(key, profile+"|") && !freshEnlaceAP(cached.at, now) {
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
