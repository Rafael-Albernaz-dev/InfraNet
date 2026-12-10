package presentation

import (
	"context"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
)

type RadioResult struct {
	Code       string               `json:"code"`
	Profile    string               `json:"profile_id"`
	Activation string               `json:"activation_id"`
	Data       *equipment.RadioView `json:"data,omitempty"`
}

func (a *App) radioCall(op, p, act string, in equipment.RadioInput) RadioResult {
	return a.radioRequest(ipcRequest{Op: op, ExpectedProfile: p, ExpectedActivation: act, Radio: &in})
}

func (a *App) radioRequest(q ipcRequest) RadioResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return radioBindingResult(q, a.callClientLocked(q))
}
func radioBindingResult(q ipcRequest, r ipcResponse) RadioResult {
	v := RadioResult{Code: string(r.Code), Profile: q.ExpectedProfile, Activation: q.ExpectedActivation}
	if r.Data != nil {
		v.Data = r.Data.Radio
	}
	return v
}
func (a *App) GetRadio(p, act, device, reading string, offset int) RadioResult {
	return a.radioCall("radio.current", p, act, equipment.RadioInput{DeviceID: device, ReadingID: reading, Offset: offset})
}
func (a *App) GetAPStationSignals(p, act string, stations []equipment.APStation) RadioResult {
	ctx, cancel := context.WithTimeout(context.Background(), ipc.Budget)
	defer cancel()
	in := equipment.RadioInput{Stations: stations}
	q := ipcRequest{Op: "radio.ap-station-signals", ExpectedProfile: p, ExpectedActivation: act, Radio: &in}
	return radioBindingResult(q, a.callBinding(ctx, q))
}
func (a *App) StartRadio(p, act string, in equipment.RadioInput) RadioResult {
	return a.radioCall("radio.start", p, act, in)
}
func (a *App) RadioStatus(p, act, job, reading string, offset int) RadioResult {
	return a.radioCall("radio.status", p, act, equipment.RadioInput{JobID: job, ReadingID: reading, Offset: offset})
}
func (a *App) CancelRadio(p, act, job string) RadioResult {
	return a.radioCall("radio.cancel", p, act, equipment.RadioInput{JobID: job})
}

func (a *App) ConfirmRadioFamily(p, act, device, family string, revision uint64, warning, critical int) RadioResult {
	return a.radioCall("radio.confirm-family", p, act, equipment.RadioInput{
		DeviceID: device, Revision: revision, Family: equipment.RadioFamily(family),
		Warning: warning, Critical: critical,
	})
}
func (a *App) GetRadioLink(p, act, device, observation, row string) RadioResult {
	return a.radioCall("radio.link-current", p, act, equipment.RadioInput{DeviceID: device, ObservationID: observation, RowID: row})
}
func (a *App) DropRadioLink(p, act string, in equipment.CPEUnlink) RadioResult {
	return a.radioCall("radio.link-drop", p, act, equipment.RadioInput{Unlink: &in})
}
func (a *App) SwitchRadioLogin(p, act string, in equipment.RadioInput) RadioResult {
	return a.radioCall("radio.link-switch", p, act, in)
}
func (a *App) ConfirmRadioLink(p, act, device, observation, row, operation string, link equipment.RadioLinkChoice) RadioResult {
	return a.radioCall("radio.link-confirm", p, act, equipment.RadioInput{
		DeviceID: device, ObservationID: observation, RowID: row, Operation: operation, Link: &link,
	})
}
