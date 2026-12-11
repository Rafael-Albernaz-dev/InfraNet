package radio

import (
	"context"
	"infradesktop/internal/modules/equipment"
)

func (s *Service) createEnlaceCPE(ctx context.Context, profile string,
	work enlaceWork, choice EnlaceChoice,
) (*RadioLink, Code) {
	state, session := work.inventory, work.session
	if blockedEnlaceTarget(work.blocks, session, state.Devices) {
		return nil, RadioCodeLinkUnconfirmed
	}
	row := session.Row
	link := &RadioLink{Concentrator: session.Concentrator, Scope: PPScope, Login: row.Login, AP: choice.AP, PPPInterface: enlaceInterface(row),
		MAC: choice.MAC, Interface: choice.Interface, BSSID: choice.BSSID, Origin: "enlace", At: PPTime(s.Now()),
		Evidence: "MAC nos APs ligados à interface PPPoE"}
	var valid bool
	link.BSSID, valid = RadioMAC(link.BSSID)
	if !valid || link.Interface == "" {
		return nil, RadioCodeLinkUnconfirmed
	}
	cpe, code := adoptEnlaceCPE(state.Devices, row)
	if code != OK {
		return nil, code
	}
	link.CPE = cpe
	if ap := device(state, choice.AP); ap != nil {
		link.APRevision = ap.Revision
	}
	if cpe := device(state, link.CPE); cpe != nil {
		link.CPERevision = cpe.Revision
	}
	operation, code := s.IDs.ID()
	if code != OK {
		return nil, code
	}
	if link.CPE == "" {
		if len(state.Devices) >= MaxDevices {
			return nil, Limit
		}
		cr := state.CredentialDefaults[string(RoleCPE)]
		if credential(state, cr) == nil {
			return nil, MissingCredential
		}
		link.CPE = operation
		d, code := newEnlaceDevice(row, operation, cr)
		if code != OK {
			return nil, code
		}
		link.NewCPE = &d
	}
	store, ok := s.Store.(equipment.RadioStore)
	if !ok {
		return nil, Unavailable
	}
	code = store.SaveRadioLink(ctx, profile, *link, operation, PPInput{
		DeviceID: session.Concentrator, ObservationID: session.Observation, RowID: row.ID})
	link.NewCPE = nil
	return link, code
}

func newEnlaceDevice(row PPRow, id, credential string) (Device, Code) {
	d := Device{ID: id, Name: "CPE " + row.Login, Address: row.Address, Port: 22,
		Role: RoleCPE, CredentialID: credential, Transport: TransportSSH, Active: true, Revision: 1}
	if !equipment.ValidText(d.Name, 80) {
		d.Name = "CPE"
		if withAddress := "CPE " + row.Address; equipment.ValidText(withAddress, 80) {
			d.Name = withAddress
		}
	}
	return d, ValidateDevice(d)
}

func adoptEnlaceCPE(devices []Device, row PPRow) (string, Code) {
	id := ""
	for _, d := range devices {
		if !CollectionActive(d) || d.Role != RoleCPE || d.Address != row.Address {
			continue
		}
		if id != "" || d.CPELogin != nil && d.CPELogin.Login != row.Login {
			return "", RadioCodeLinkUnconfirmed
		}
		id = d.ID
	}
	return id, OK
}
