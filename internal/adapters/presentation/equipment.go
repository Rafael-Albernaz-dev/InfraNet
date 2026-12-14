package presentation

import (
	"context"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
)

type EquipmentResult struct {
	Error      string          `json:"error,omitempty"`
	Code       string          `json:"code"`
	Profile    string          `json:"profile_id"`
	Activation string          `json:"activation_id"`
	Data       *equipment.View `json:"data,omitempty"`
}
type CredentialInput struct {
	ID        string `json:"id"`
	Operation string `json:"operation_id"`
	Revision  uint64 `json:"revision"`
	Alias     string `json:"alias"`
	User      string `json:"user"`
	Secret    string `json:"secret"`
	Affected  int    `json:"affected_links"`
}

func (a *App) equipmentCall(op, profile, activation string, input ipcEquipmentInput) EquipmentResult {
	ctx, cancel := context.WithTimeout(context.Background(), ipc.Budget)
	defer cancel()
	r := a.callBinding(ctx, ipcRequest{Op: op, ExpectedProfile: profile, ExpectedActivation: activation, Equipment: &input})
	result := EquipmentResult{Code: string(r.Code), Profile: profile, Activation: activation}
	if r.ErrorDetail != nil {
		result.Error = r.ErrorDetail.Reason
	}
	if r.Data != nil {
		result.Data = r.Data.Equipment
	}
	return result
}
func (a *App) ListEquipment(profile, activation, search string, cursor int, inactive bool) EquipmentResult {
	return a.equipmentCall("inventory.list", profile, activation, ipcEquipmentInput{Search: search, Cursor: cursor, Inactive: inactive})
}
func (a *App) EquipmentCounters(profile, activation string) EquipmentResult {
	return a.equipmentCall("inventory.counters", profile, activation, ipcEquipmentInput{})
}
func (a *App) GetEquipment(profile, activation, id string) EquipmentResult {
	return a.equipmentCall("inventory.get", profile, activation, ipcEquipmentInput{ID: id})
}
func (a *App) SaveEquipment(profile, activation string, d DeviceInput) EquipmentResult {
	op := deviceOperation(d)
	return a.equipmentCall(op, profile, activation, makeDeviceInput(d))
}
func (a *App) SetEquipmentActive(profile, activation, id, operation string, revision uint64, active bool) EquipmentResult {
	return a.equipmentCall("inventory.set-active", profile, activation, ipcEquipmentInput{ID: id, Operation: operation, Revision: revision, Active: active})
}
func (a *App) ListCredentials(profile, activation string, cursor int) EquipmentResult {
	return a.equipmentCall("credential.list", profile, activation, ipcEquipmentInput{Cursor: cursor})
}
func (a *App) PutCredential(profile, activation string, d CredentialInput) EquipmentResult {
	return a.equipmentCall("credential.put", profile, activation, ipcEquipmentInput{ID: d.ID, Operation: d.Operation, Revision: d.Revision, Alias: d.Alias, User: d.User, Secret: d.Secret, Affected: d.Affected})
}
func (a *App) InspectTrust(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("trust.inspect", profile, activation, ipcEquipmentInput{ID: id, Operation: operation, Revision: revision})
}

type TrustConfirmInput struct {
	ID          string `json:"id"`
	Operation   string `json:"operation_id"`
	JobID       string `json:"job_id"`
	Fingerprint string `json:"fingerprint"`
	Revision    uint64 `json:"revision"`
}

func (a *App) ConfirmTrust(profile, activation string, input TrustConfirmInput) EquipmentResult {
	return a.equipmentCall("trust.confirm", profile, activation, ipcEquipmentInput{
		ID:          input.ID,
		Operation:   input.Operation,
		JobID:       input.JobID,
		Fingerprint: input.Fingerprint,
		Revision:    input.Revision,
	})
}
func (a *App) StartQuery(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("device.query-start", profile, activation, ipcEquipmentInput{ID: id, Operation: operation, Revision: revision})
}
func (a *App) QueryStatus(profile, activation, job string) EquipmentResult {
	return a.equipmentCall("device.query-status", profile, activation, ipcEquipmentInput{JobID: job})
}
func (a *App) CancelQuery(profile, activation, job string) EquipmentResult {
	return a.equipmentCall("device.query-cancel", profile, activation, ipcEquipmentInput{JobID: job})
}

func (a *App) EnrollmentStatus(profile, activation, id, operation string) EquipmentResult {
	return a.equipmentCall("inventory.enroll-status", profile, activation, ipcEquipmentInput{ID: id, Operation: operation})
}

func (a *App) ResetTrust(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("trust.reset", profile, activation, ipcEquipmentInput{ID: id, Operation: operation, Revision: revision})
}
