package presentation

import (
	"context"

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
	ctx, cancel := context.WithTimeout(context.Background(), ipc.Budget)
	defer cancel()
	r := a.callBinding(ctx, ipcRequest{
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
