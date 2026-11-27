package presentation

func (a *App) DeleteCredential(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("credential.delete", profile, activation, ipcEquipmentInput{ID: id, Operation: operation, Revision: revision})
}
