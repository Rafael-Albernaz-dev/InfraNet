package inventory

import (
	"context"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func pulsePolicyTarget(q Command) equipment.PulsePolicyTarget {
	return equipment.PulsePolicyTarget{DeviceID: q.ID, GroupID: q.GroupID}
}

func pulsePolicyWrite(op string) bool {
	return op == equipment.SetPulsePolicyOp || op == equipment.RemovePulsePolicyOp
}

func (s *Service) authorizePulsePolicyWrite(ctx context.Context, q Command, v *View) Code {
	if !matchingScopeProfile(q) {
		return Changed
	}
	auth, ok := s.Auth.(interface {
		WithAdministrator(context.Context, uint32, access.Command, func(uint64, string) Code) Code
	})
	if !ok {
		return Code(foundation.Denied)
	}
	return auth.WithAdministrator(ctx, q.UID, q.Scope, func(version uint64, actor string) Code {
		if q.Authority != 0 && q.Authority != version {
			return Changed
		}
		q.Authority, q.PulsePolicyActor = version, actor
		return s.mutate(ctx, q, v)
	})
}

func validatePulsePolicyCommand(q Command) Code {
	target := pulsePolicyTarget(q)
	if !target.Valid() || !ValidID(q.Operation) || !q.PulsePolicy.Valid() {
		return Invalid
	}
	company := target == (equipment.PulsePolicyTarget{})
	if q.Op == equipment.RemovePulsePolicyOp {
		if company || q.PulsePolicy != (equipment.PulsePolicy{}) {
			return Invalid
		}
	} else if company {
		if q.PulsePolicy.PingSeconds == 0 || q.PulsePolicy.LossesToOffline == 0 || q.PulsePolicy.ReadSeconds == 0 {
			return Invalid
		}
	} else if q.PulsePolicy == (equipment.PulsePolicy{}) {
		return Invalid
	}
	return OK
}

func readPulsePolicy(st *State, q Command, v *View) Code {
	if q.ID != "" && q.GroupID != "" {
		return Invalid
	}
	groupID := q.GroupID
	if q.ID != "" {
		device := DeviceByID(st, q.ID)
		if device == nil {
			return Invalid
		}
		groupID = device.GroupID
	} else if !groupExists(st.Groups, groupID) {
		return Invalid
	}
	view := st.ResolvePulsePolicy(q.ID, groupID)
	v.PulsePolicy = &view
	return OK
}

func (s *Service) setPulsePolicy(st *State, q Command, v *View) Code {
	if q.Op == equipment.RemovePulsePolicyOp && st.PulsePolicyAt(pulsePolicyTarget(q)).PulsePolicy == (equipment.PulsePolicy{}) {
		return Revision
	}
	record := equipment.PulsePolicyRecord{
		PulsePolicy: q.PulsePolicy, Revision: q.Revision, AlteredBy: q.PulsePolicyActor, AlteredAt: PPTime(s.Now()),
	}
	if code := st.PutPulsePolicy(pulsePolicyTarget(q), record); code != OK {
		return code
	}
	return readPulsePolicy(st, q, v)
}
