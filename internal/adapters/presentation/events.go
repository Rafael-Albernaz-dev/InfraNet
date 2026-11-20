package presentation

import (
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
)

type EventsResult struct {
	Code       string                `json:"code"`
	Profile    string                `json:"profile_id"`
	Activation string                `json:"activation_id"`
	Data       *equipment.EventsView `json:"data,omitempty"`
}

func (a *App) ListEvents(profile, activation string, input equipment.EventsInput) EventsResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.client.Call(a.ctx, ipc.Request{
		Op:                 "events.list",
		ExpectedProfile:    profile,
		ExpectedActivation: activation,
		Events:             &input,
	})
	out := EventsResult{Code: string(r.Code), Profile: profile, Activation: activation}
	if r.Data != nil {
		out.Data = r.Data.Events
	}
	return out
}
