package radio

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"strings"
)

func (s *Service) handleEnlace(ctx context.Context, q Command, in RadioInput, v *RadioView) Code {
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok {
		return Unavailable
	}
	if q.Op == "radio.interface-aps" {
		var code Code
		v.InterfaceAPs, code = store.InterfaceAPs(ctx, q.Scope.Profile)
		s.enlaceMu.Lock()
		if s.enlaceVLANProfile == q.Scope.Profile {
			v.VLANSuggestions = s.enlaceVLAN
		}
		s.enlaceMu.Unlock()
		return code
	}
	if q.Op == "radio.set-interface-aps" {
		if in.MapMove != nil && !in.MapMove.Append {
			return s.correctAPMap(ctx, q, *in.MapMove)
		}
		return s.setInterfaceAPs(ctx, q, in, v)
	}
	row, code := s.enlaceSessionRow(ctx, q, in)
	if code != OK {
		return code
	}
	key := enlaceKey(q.Scope.Profile, in.DeviceID, row.Login)
	s.enlaceMu.Lock()
	saved := s.enlaceViews[key]
	s.enlacePriority = key
	if q.Op == "radio.enlace-confirm" {
		if !validEnlaceConfirmation(row, saved, in.ConfirmAP) {
			s.enlaceMu.Unlock()
			return RadioCodeLinkUnconfirmed
		}
		s.enlaceChoice[enlaceChoiceKey(key, row.Caller)] = in.ConfirmAP
	}
	s.enlaceMu.Unlock()
	bindings, code := store.InterfaceAPs(ctx, q.Scope.Profile)
	if code != OK {
		return code
	}
	view := currentEnlaceView(row, in.DeviceID, bindings, saved)
	if code = s.enrichEnlaceView(ctx, q.Scope.Profile, in.DeviceID, row, &view); code != OK {
		return code
	}
	v.Enlace, v.InterfaceAPs, v.Link = &view, bindings, view.Link
	return OK
}
func (s *Service) setInterfaceAPs(ctx context.Context, q Command, in RadioInput, v *RadioView) Code {
	binding, code := interfaceAPBinding(in)
	if code != OK {
		return code
	}
	in.DeviceID, in.Interface = binding.Concentrator, binding.Interface
	if code := s.validEnlaceInterface(ctx, q.Scope.Profile, in); code != OK {
		return code
	}
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok {
		return Unavailable
	}
	if code := store.SetInterfaceAPs(ctx, q.Scope.Profile, binding); code != OK {
		return code
	}
	s.enlaceMu.Lock()
	s.enlaceViews = map[string]equipment.EnlaceView{}
	s.enlaceChoice = map[string]string{}
	s.enlaceMu.Unlock()
	v.InterfaceAPs, code = store.InterfaceAPs(ctx, q.Scope.Profile)
	return code
}

func interfaceAPBinding(in RadioInput) (equipment.InterfaceAPs, Code) {
	binding := equipment.InterfaceAPs{Concentrator: in.DeviceID, Interface: in.Interface, APs: in.APs}
	if m := in.MapMove; m != nil {
		if !m.Append || m.From != "" || m.Revision != 0 || m.Operation != "" ||
			in.DeviceID != "" || in.Interface != "" || len(in.APs) != 0 || !access.ValidCompanyID(m.AP) {
			return equipment.InterfaceAPs{}, Invalid
		}
		binding = equipment.InterfaceAPs{Concentrator: m.Concentrator, Interface: m.To, APs: []string{m.AP}, Append: true}
	}
	if !access.ValidCompanyID(binding.Concentrator) || !ValidText(binding.Interface, 80) || len(binding.APs) > MaxDevices {
		return equipment.InterfaceAPs{}, Invalid
	}
	return binding, OK
}

func (s *Service) enlaceSessionRow(ctx context.Context, q Command, in RadioInput) (PPRow, Code) {
	if !validRadioSourceIDs(in) {
		return PPRow{}, Invalid
	}
	pp, ok := s.Store.(PPStore)
	if !ok {
		return PPRow{}, Unavailable
	}
	current, code := pp.PPCurrent(ctx, q.Scope.Profile, in.DeviceID)
	if code != OK {
		return PPRow{}, code
	}
	row, code := s.readEnlaceSessionRow(ctx, q, in, pp, current)
	if code != OK {
		return PPRow{}, code
	}
	sessions := []equipment.EnlaceSession{{Concentrator: in.DeviceID, Row: row}}
	if code := s.resolveEnlaceSessions(ctx, q.Scope.Profile, sessions); code != OK {
		return PPRow{}, code
	}
	return sessions[0].Row, OK
}

func (s *Service) readEnlaceSessionRow(ctx context.Context, q Command, in RadioInput, pp PPStore, current PPView) (PPRow, Code) {
	if current.Current != nil && current.Current.ID == in.ObservationID {
		source := PPInput{DeviceID: in.DeviceID, ObservationID: in.ObservationID, RowID: in.RowID}
		detail, code := pp.PPSession(ctx, q.Scope.Profile, source)
		if code != OK && code != ObservationMissing {
			return PPRow{}, code
		}
		if code == OK && len(detail.Rows) == 1 {
			row := detail.Rows[0]
			if in.Session == nil || row.Login == in.Session.Login && strings.EqualFold(row.Caller, in.Session.Caller) {
				return row, OK
			}
			return PPRow{}, equipment.CodePingSessionChanged
		}
	}
	if in.Session == nil {
		return PPRow{}, ObservationMissing
	}
	session, code := s.currentBindSession(ctx, q.Scope.Profile, in.DeviceID, 0, *in.Session)
	return session.Row, code
}
func validEnlaceChoice(view equipment.EnlaceView, ap string) bool {
	if view.State != "two" {
		return false
	}
	for _, choice := range view.Choices {
		if choice.AP == ap {
			return true
		}
	}
	return false
}
func currentEnlaceView(row PPRow, concentrator string, bindings []equipment.InterfaceAPs, saved equipment.EnlaceView) equipment.EnlaceView {
	view := equipment.EnlaceView{State: "unlinked", Interface: enlaceInterface(row), Login: row.Login, Address: row.Address}
	for _, b := range bindings {
		if b.Concentrator == concentrator && b.Interface == view.Interface {
			view.APs = b.APs
		}
	}
	if len(view.APs) > 0 {
		view.State = "mounting"
	}
	if saved.Login == row.Login && saved.Address == row.Address && saved.Interface == view.Interface &&
		strings.EqualFold(saved.MAC, row.Caller) {
		view = saved
	}
	if row.State == "OFFLINE" {
		view.State = "offline"
	} else if row.Duplicates > 1 {
		view.State = "duplicate"
		view.Link = nil
	}
	return view
}
func validEnlaceConfirmation(row PPRow, view equipment.EnlaceView, ap string) bool {
	return validEnlaceChoice(view, ap) && strings.EqualFold(view.MAC, row.Caller) && view.Address == row.Address &&
		view.Interface == enlaceInterface(row)
}
