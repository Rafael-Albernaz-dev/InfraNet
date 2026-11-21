package inventory

import "infradesktop/internal/modules/equipment"

func mergeDeviceEdit(next *Device, current Device, base equipment.DeviceEditBase) bool {
	return mergeEditField(&next.Address, current.Address, base.Address) &&
		mergeEditField(&next.Port, current.Port, base.Port) &&
		mergeEditField(&next.Transport, current.Transport, base.Transport) &&
		mergeEditField(&next.Role, current.Role, base.Role) &&
		mergeEditField(&next.GroupID, current.GroupID, base.GroupID) &&
		mergeEditField(&next.CredentialID, current.CredentialID, base.CredentialID)
}

func mergeEditField[T comparable](draft *T, current, base T) bool {
	if *draft == base {
		*draft = current
		return true
	}
	return current == base
}
