package radio

import "context"

func (s *Service) dispatchRadioView(ctx context.Context, q Command, in RadioInput, store RadioStore, v *RadioView) Code {
	switch q.Op {
	case "radio.interface-aps", "radio.set-interface-aps", "radio.enlace", "radio.enlace-confirm":
		return s.handleEnlace(ctx, q, in, v)
	case "radio.status", "radio.cancel":
		return s.handleRadioJob(ctx, q, in, store, v)
	case "radio.ap-station-signals":
		return s.apStationSignals(q, in, v)
	case "radio.current", "radio.confirm-family":
		return s.handleRadioCurrent(ctx, q, in, store, v)
	case "radio.link-current", "radio.index-current", "radio.link-confirm":
		return s.handleRadioLink(ctx, q, in, store, v)
	case "radio.link-drop":
		return s.handleDropCPELink(ctx, q.Scope.Profile, in.Unlink)
	case "radio.link-switch":
		return s.switchCPELogin(ctx, q, in, v)
	case "radio.start":
		var c Code
		v.Job, c = s.startRadio(ctx, q, in)
		return c
	}
	return Invalid
}
