package presentation

import (
	"net/url"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type MaintenanceInput struct {
	ID        string `json:"id"`
	Operation string `json:"operation_id"`
	Revision  uint64 `json:"revision"`
	Until     string `json:"until"`
	Reason    string `json:"reason"`
}

func (a *App) SetEquipmentNote(profile, activation, id, operation string, revision uint64, note string) EquipmentResult {
	return a.equipmentCall("inventory.set-note", profile, activation, ipcEquipmentInput{
		ID: id, Operation: operation, Revision: revision, Note: note,
	})
}

func (a *App) StartEquipmentMaintenance(profile, activation string, input MaintenanceInput) EquipmentResult {
	return a.equipmentCall("inventory.maintenance-start", profile, activation, ipcEquipmentInput{
		ID:                input.ID,
		Operation:         input.Operation,
		Revision:          input.Revision,
		MaintenanceUntil:  input.Until,
		MaintenanceReason: input.Reason,
	})
}

func (a *App) EndEquipmentMaintenance(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("inventory.maintenance-end", profile, activation, ipcEquipmentInput{
		ID: id, Operation: operation, Revision: revision,
	})
}

func (a *App) TrashEquipment(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("inventory.trash", profile, activation, ipcEquipmentInput{
		ID: id, Operation: operation, Revision: revision,
	})
}

func (a *App) RestoreEquipment(profile, activation, id, operation string, revision uint64) EquipmentResult {
	return a.equipmentCall("inventory.restore", profile, activation, ipcEquipmentInput{
		ID: id, Operation: operation, Revision: revision,
	})
}

func (a *App) ListTrashedEquipment(profile, activation, search string, cursor int) EquipmentResult {
	return a.equipmentCall("inventory.list", profile, activation, ipcEquipmentInput{
		Search: search, Cursor: cursor, Trashed: true, All: true,
	})
}

func (a *App) CopyText(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || len(trimmed) > 512 {
		return "INVALID_REQUEST"
	}
	a.mu.Lock()
	clip, ctx := a.clipboard, a.ctx
	a.mu.Unlock()
	if clip == nil || clip(ctx, trimmed) != nil {
		return "CLIPBOARD_UNAVAILABLE"
	}
	return "OK"
}

func (a *App) OpenExternalURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "INVALID_REQUEST"
	}
	app := application.Get()
	if app == nil || app.Browser.OpenURL(parsed.String()) != nil {
		return "UNAVAILABLE"
	}
	return "OK"
}

func (a *App) OpenWindow(route string) string {
	a.mu.Lock()
	w := a.windows
	a.mu.Unlock()
	if w == nil {
		return "UNAVAILABLE"
	}
	return w.OpenWindow(route)
}

func (a *App) SetWindowTitle(title string) {
	a.mu.Lock()
	w := a.windows
	a.mu.Unlock()
	if w != nil {
		w.SetCurrentTitle(title)
	}
}

func (a *App) CloseSecondaryWindows() {
	a.mu.Lock()
	w := a.windows
	a.mu.Unlock()
	if w != nil {
		w.CloseAllSecondary()
	}
}
