package presentation

import "infradesktop/internal/modules/equipment"

type PulsePolicyInput struct {
	DeviceID  string                `json:"device_id"`
	GroupID   string                `json:"group_id"`
	Operation string                `json:"operation_id"`
	Revision  uint64                `json:"revision"`
	Policy    equipment.PulsePolicy `json:"policy"`
}

func (a *App) SetEquipmentPulsePolicy(profile, activation string, input PulsePolicyInput) EquipmentResult {
	return a.equipmentCall(equipment.SetPulsePolicyOp, profile, activation, ipcEquipmentInput{
		ID: input.DeviceID, GroupID: input.GroupID, Operation: input.Operation, Revision: input.Revision,
		PingSeconds: input.Policy.PingSeconds, LossesToOffline: input.Policy.LossesToOffline, ReadSeconds: input.Policy.ReadSeconds,
	})
}

func (a *App) GetGroupPulsePolicy(profile, activation, groupID string) EquipmentResult {
	return a.equipmentCall("inventory.get", profile, activation, ipcEquipmentInput{GroupID: groupID})
}

func (a *App) ListEquipmentPulsePolicies(profile, activation string) EquipmentResult {
	return a.equipmentCall(equipment.ListPulsePoliciesOp, profile, activation, ipcEquipmentInput{})
}

func (a *App) RemoveEquipmentPulsePolicy(profile, activation string, input PulsePolicyInput) EquipmentResult {
	return a.equipmentCall(equipment.RemovePulsePolicyOp, profile, activation, ipcEquipmentInput{
		ID: input.DeviceID, GroupID: input.GroupID, Operation: input.Operation, Revision: input.Revision,
	})
}
