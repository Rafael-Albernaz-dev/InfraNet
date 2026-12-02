package presentation

import (
	"context"

	"fmt"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"io"
)

type DeviceLogResult struct {
	Code       string             `json:"code"`
	Profile    string             `json:"profile_id"`
	Activation string             `json:"activation_id"`
	Data       *equipment.LogView `json:"data,omitempty"`
}

func (a *App) ListDeviceLog(profile, activation string, input equipment.LogInput) DeviceLogResult {
	ctx, cancel := context.WithTimeout(context.Background(), ipc.Budget)
	defer cancel()
	return deviceLogResult(profile, activation, a.callBinding(ctx, deviceLogRequest("log.list", profile, activation, input)))
}

func (a *App) ReadDeviceLog(profile, activation, deviceID string) DeviceLogResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.deviceLogCallLocked("log.read", profile, activation, equipment.LogInput{DeviceID: deviceID})
}

func (a *App) ExportDeviceLog(profile, activation string, input equipment.LogInput) string {
	a.mu.Lock()
	if a.ppExporting {
		a.mu.Unlock()
		return "BUSY"
	}
	a.ppExporting = true
	generation := a.ppGeneration
	picker, ctx := a.saveDialog, a.ctx
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.ppExporting = false; a.mu.Unlock() }()
	check := func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.ppGeneration {
			return "PROFILE_CHANGED"
		}
		probe := input
		probe.Offset, probe.Limit = 0, 1
		return a.deviceLogCallLocked("log.list", profile, activation, probe).Code
	}
	if code := check(); code != "OK" {
		return code
	}
	path, err := picker(ctx, saveDialogOptions{
		Title:           "Exportar log do equipamento",
		DefaultFilename: "log-equipamento.txt",
		Filters:         []fileFilter{{DisplayName: "Log de texto", Pattern: "*.txt"}},
	})
	if err != nil {
		return "EXPORT_UNAVAILABLE"
	}
	if path == "" {
		return "EXPORT_CANCELLED"
	}
	produce := func(w io.Writer) string { return a.writeDeviceLogExport(w, profile, activation, input, generation) }
	publish := func(fn func() string) string {
		if code := check(); code != "OK" {
			return code
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.ppGeneration {
			return "PROFILE_CHANGED"
		}
		return fn()
	}
	return writePPExportFile(path, ".txt", produce, publish, a.ppExportFS)
}

func (a *App) writeDeviceLogExport(
	w io.Writer, profile, activation string, input equipment.LogInput, generation uint64,
) string {
	logins, catalogCode := a.loadExportCatalogLogins(profile, activation, generation)
	if catalogCode != equipment.OK {
		return string(catalogCode)
	}
	mask := devicelog.LoginMasker(logins)
	// ignored: only the write error is needed here.
	if _, err := io.WriteString(w, "Quando\tCategoria\tSeveridade\tRepetida\tEvento\tMensagem\n"); err != nil {
		return "EXPORT_UNAVAILABLE"
	}
	page := input
	page.Offset = 0
	page.Limit = equipment.LogMaxLimit
	for {
		a.mu.Lock()
		if generation != a.ppGeneration {
			a.mu.Unlock()
			return "PROFILE_CHANGED"
		}
		r := a.deviceLogCallLocked("log.list", profile, activation, page)
		a.mu.Unlock()
		if r.Code != "OK" {
			return r.Code
		}
		if r.Data == nil {
			return "EXPORT_UNAVAILABLE"
		}
		for _, row := range r.Data.Rows {
			ev := row.Event
			if ev == "" {
				ev = "-"
			}
			repeat := row.Repeat
			if repeat < 1 {
				repeat = 1
			}
			// ignored: only the write error is needed here.
			if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%dx\t%s\t%s\n",
				row.LastAt, row.Category, row.Severity, repeat, ev,
				mask(row.Message)); err != nil {
				return "EXPORT_UNAVAILABLE"
			}
		}
		if !r.Data.More || len(r.Data.Rows) == 0 {
			break
		}
		page.Offset += len(r.Data.Rows)
	}
	return "OK"
}

func (a *App) loadExportCatalogLogins(profile, activation string, generation uint64) (map[string]bool, equipment.Code) {
	return devicelog.CatalogLogins(func(in equipment.PPInput) (*equipment.PPView, equipment.Code) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.ppGeneration {
			return nil, equipment.Changed
		}
		r := a.ppCallLocked("pppoe.ppp-list", profile, activation, in)
		if r.Code != string(equipment.OK) || r.Data == nil {
			return nil, equipment.Unavailable
		}
		r.Data.More = r.Data.Next != ""
		return r.Data, equipment.OK
	})
}

func (a *App) deviceLogCallLocked(op, profile, activation string, input equipment.LogInput) DeviceLogResult {
	return deviceLogResult(profile, activation, a.callClientLocked(deviceLogRequest(op, profile, activation, input)))
}

func deviceLogRequest(op, profile, activation string, input equipment.LogInput) ipcRequest {
	return ipcRequest{
		Op:                 op,
		ExpectedProfile:    profile,
		ExpectedActivation: activation,
		DeviceLog:          &input,
	}
}

func deviceLogResult(profile, activation string, r ipcResponse) DeviceLogResult {
	out := DeviceLogResult{Code: string(r.Code), Profile: profile, Activation: activation}
	if r.Data != nil {
		out.Data = r.Data.DeviceLog
	}
	return out
}
