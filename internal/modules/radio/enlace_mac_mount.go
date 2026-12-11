package radio

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

type enlaceMACStore interface {
	ClaimEnlaceMACAttempt(context.Context, string, equipment.CPEBindEffect) Code
	RecordEnlaceMACAttempt(context.Context, string, equipment.CPEBindEffect, Code) Code
	PruneEnlaceMACAttempts(context.Context, string, time.Time) Code
	SaveEnlaceMACLink(context.Context, string, equipment.CPEBindEffect) Code
}

func (s *Service) mountMACEnlace(ctx context.Context, profile string, work enlaceWork, active func() bool) {
	session := work.session
	key := enlaceKey(profile, session.Concentrator, session.Row.Login)
	match := work.mac.match(session.Row.Caller, s.Now())
	s.enlaceMu.Lock()
	choiceKey := enlaceChoiceKey(key, session.Row.Caller)
	selected := s.enlaceChoice[choiceKey]
	view := s.enlaceViews[key]
	s.enlaceMu.Unlock()
	choice, ok := chosenEnlaceAP(match, selected)
	if !ok || !active() {
		return
	}
	if match.State == EnlaceTwo {
		view.Choices = []equipment.EnlaceChoice{{AP: choice.AP, Signal: choice.Signal}}
	}
	view.APs = []string{choice.AP}
	view.State, view.Stage = "mounting", 3
	s.setEnlaceView(key, view)
	link, code := s.verifyMACEnlace(ctx, profile, work, choice, active)
	switch code {
	case OK:
		view.State, view.Stage, view.Link = "ready", 5, link
	case Limit:
		// Keep the station visible for manual binding after the automatic budget is used.
		view.State = "suggested"
	default:
		view.State, view.Reason = "failed", string(code)
	}
	s.setEnlaceView(key, view)
}

func (s *Service) verifyMACEnlace(ctx context.Context, profile string, work enlaceWork,
	choice EnlaceChoice, active func() bool,
) (*RadioLink, Code) {
	store, ok := s.Store.(enlaceMACStore)
	if !ok {
		return nil, Unavailable
	}
	session := work.session
	plan, known, code := s.prepareMACEnlace(ctx, profile, work, choice)
	if code != OK {
		return nil, code
	}
	target := plan
	guard := func() Code {
		if !active() {
			return Changed
		}
		if known {
			if code := s.guardMACEnlaceTarget(ctx, profile, target); code != OK {
				return code
			}
		}
		// ignored: the resolver validates current online login, address and caller-id.
		_, code := s.currentBindSession(ctx, profile, session.Concentrator, 0, *plan.Source.Session)
		return code
	}
	if code = guard(); code != OK {
		return nil, code
	}
	if code = s.attemptMACEnlace(ctx, profile, &plan, known, store, guard); code != OK {
		return nil, code
	}
	if code = guard(); code != OK {
		return nil, code
	}
	plan.Link.At = PPTime(s.Now())
	code = store.SaveEnlaceMACLink(ctx, profile, plan.CPEBindEffect)
	return &plan.Link, code
}

func (s *Service) guardMACEnlaceTarget(ctx context.Context, profile string, plan cpeBindPlan) Code {
	state, code := s.ContactDevice(ctx, profile, plan.Device.ID)
	if code != OK {
		return code
	}
	d := device(&state, plan.Device.ID)
	cr := credential(&state, plan.Device.CredentialID)
	if !sameRadioTarget(d, plan.Device) || cr == nil || cr.Metadata.Revision != plan.CredentialRevision {
		return Revision
	}
	if refusedCPERevision(d, cr) {
		return RadioCodeRemoteAuthFailed
	}
	return OK
}

func (s *Service) attemptMACEnlace(ctx context.Context, profile string, plan *cpeBindPlan,
	known bool, store enlaceMACStore, guard func() Code,
) Code {
	if !known {
		if code := store.ClaimEnlaceMACAttempt(ctx, profile, plan.CPEBindEffect); code != OK {
			return code
		}
	}
	before := plan.Device
	readCtx, cancel := context.WithTimeout(ctx, QueryBudget)
	code := s.readVerifiedCPE(readCtx, profile, plan.Operation, plan, guard, nil)
	cancel()
	if !known {
		if saved := store.RecordEnlaceMACAttempt(ctx, profile, plan.CPEBindEffect, code); saved != OK {
			return saved
		}
		return code
	}
	if code == Changed || code == Cancelled || code == Revision {
		return code
	}
	if code != OK {
		return s.recordEnlaceReadFailure(ctx, profile, before, plan.CredentialRevision, code)
	}
	plan.Device.LastAttempt = &Attempt{Code: OK, State: "SUCCEEDED", At: PPTime(s.Now()),
		CredentialRevision: plan.CredentialRevision}
	return OK
}

func (s *Service) prepareMACEnlace(ctx context.Context, profile string, work enlaceWork, choice EnlaceChoice,
) (cpeBindPlan, bool, Code) {
	var plan cpeBindPlan
	session, ap := work.session, work.mac.byAP[choice.AP]
	row := session.Row
	if ap == nil || choice.Interface == "" || !equipment.AutoTrustConfirmed(choice.MAC, row.Caller) {
		return plan, false, RadioCodeLinkUnconfirmed
	}
	bssid, valid := RadioMAC(choice.BSSID)
	if !valid {
		return plan, false, RadioCodeLinkUnconfirmed
	}
	at, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(ap))
	if err != nil || !freshEnlaceMAC(at, s.Now()) {
		return plan, false, RadioCodeLinkUnconfirmed
	}
	state, code := s.enlaceInventory(ctx, profile, work)
	if code != OK {
		return plan, false, code
	}
	operation, code := s.IDs.ID()
	if code != OK {
		return plan, false, code
	}
	d, known, code := automaticMACDevice(state, row, operation)
	if code != OK {
		return plan, false, code
	}
	cr := credential(&state, d.CredentialID)
	if cr == nil {
		return plan, false, MissingCredential
	}
	if refusedCPERevision(&d, cr) {
		return plan, false, RadioCodeRemoteAuthFailed
	}
	if known && !automaticMACContactDue(d, cr.Metadata.Revision, s.Now()) {
		return plan, false, Limit
	}
	identity := equipment.IdentityOfSession(row)
	return cpeBindPlan{CPEBindEffect: equipment.CPEBindEffect{
		Device: d, CredentialRevision: cr.Metadata.Revision, Operation: operation, Registration: ap.ID,
		Source: PPInput{DeviceID: session.Concentrator, Session: &identity},
		Link: RadioLink{Origin: LinkOriginMAC, At: PPTime(s.Now()), Scope: PPScope, AP: ap.DeviceID, CPE: d.ID,
			Login: row.Login, Concentrator: session.Concentrator, PPPInterface: enlaceInterface(row), MAC: choice.MAC,
			BSSID: bssid, Interface: choice.Interface},
	}, row: row}, known, OK
}

func (s *Service) enlaceInventory(ctx context.Context, profile string, work enlaceWork) (State, Code) {
	if work.inventory != nil {
		return *work.inventory, OK
	}
	return s.Store.ReadEquipment(ctx, profile)
}

func automaticMACDevice(state State, row PPRow, operation string) (Device, bool, Code) {
	id, code := adoptEnlaceCPE(state.Devices, row)
	if code != OK {
		return Device{}, false, code
	}
	if d := device(&state, id); d != nil {
		return *d, true, OK
	}
	cr := state.CredentialDefaults[string(RoleCPE)]
	if cr == "" {
		return Device{}, false, MissingCredential
	}
	d := Device{ID: operation, Name: "CPE " + row.Login, Address: row.Address, Port: 22,
		Role: RoleCPE, CredentialID: cr, Transport: TransportSSH, Active: true, Revision: 1}
	return d, false, ValidateDevice(d)
}

func automaticMACContactDue(d Device, revision uint64, now time.Time) bool {
	if d.LastAttempt != nil && d.LastAttempt.Code == OK {
		return true
	}
	return inventory.BasicContactDue(d, revision, now)
}
