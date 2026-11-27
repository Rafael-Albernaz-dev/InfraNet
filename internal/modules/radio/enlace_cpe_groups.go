package radio

import "context"

type enlaceCPEGroupStore interface {
	InheritEnlaceCPEGroups(context.Context, string, []RadioLink) Code
}

func (s *Service) inheritLinkedCPEGroups(ctx context.Context, profile string, links map[string]RadioLink, devices map[string]Device) {
	store, ok := s.Store.(enlaceCPEGroupStore)
	if !ok {
		return
	}
	var inherited []RadioLink
	for _, link := range links {
		cpe, ap, concentrator := devices[link.CPE], devices[link.AP], devices[link.Concentrator]
		if link.Scope == PPScope && confirmedLocalLink(link) && CollectionActive(cpe) && cpe.GroupID == "" &&
			CollectionActive(ap) && ap.GroupID != "" && CollectionActive(concentrator) {
			inherited = append(inherited, link)
		}
	}
	if len(inherited) != 0 {
		// ignored: retry group metadata on a later round without interrupting reading or binding.
		_ = store.InheritEnlaceCPEGroups(ctx, profile, inherited)
	}
}
