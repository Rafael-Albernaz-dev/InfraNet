package radio

import (
	"context"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func (s *Service) handleDropCPELink(ctx context.Context, profile string, in *equipment.CPEUnlink) Code {
	if !validCPELinkChange(in) {
		return Invalid
	}
	store, ok := s.Store.(equipment.CPELinkStore)
	if !ok {
		return Unavailable
	}
	return store.UnlinkCPE(ctx, profile, *in)
}

func validCPELinkChange(in *equipment.CPEUnlink) bool {
	return in != nil && in.Revision != 0 && access.ValidCompanyID(in.Operation) &&
		(in.Scope == "" || in.Scope == equipment.PPScope || in.Scope == equipment.APClientLinkScope) &&
		access.ValidCompanyID(in.Pair.CPE) && access.ValidCompanyID(in.Pair.Concentrator) && ValidText(in.Pair.Login, 256)
}
