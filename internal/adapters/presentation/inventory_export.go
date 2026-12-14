package presentation

import (
	"encoding/csv"
	"io"

	"infradesktop/internal/modules/equipment"
)

var inventoryCSVColumns = map[string]string{
	"equipment": "Equipamento", "status": "Estado", "last_online": "Visto online por último",
	"role": "Papel", "group": "Grupo", "model": "Modelo", "address": "Endereço",
	"online": "Clientes online", "offline": "Clientes offline", "uptime": "Uptime",
	"cpu": "CPU", "last_reading": "Última leitura", "last_reboot": "Último reinício",
	"latency": "Latência", "loss": "Perda", "memory": "Memória",
	"temperature": "Temperatura", "voltage": "Tensão", "system": "Sistema",
	"query": "Consulta", "config": "Configuração", "note": "Observação",
	"client_login": "Login do cliente",
}

// ExportInventory saves the current inventory view through the native file dialog.
func (a *App) ExportInventory(profile, activation string, columns []string, rows [][]string) string {
	header := inventoryCSVHeader(columns, rows)
	if len(header) == 0 || profile == "" || activation == "" {
		return "INVALID_REQUEST"
	}
	a.mu.Lock()
	if a.ppExporting {
		a.mu.Unlock()
		return "BUSY"
	}
	a.ppExporting = true
	generation, picker, ctx := a.ppGeneration, a.saveDialog, a.ctx
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.ppExporting = false; a.mu.Unlock() }()
	if code := a.EquipmentCounters(profile, activation).Code; code != "OK" {
		return code
	}
	path, err := picker(ctx, saveDialogOptions{
		Title:           "Exportar inventário — o CSV pode conter dados identificáveis",
		DefaultFilename: "inventario.csv",
		Filters:         []fileFilter{{DisplayName: "CSV", Pattern: "*.csv"}},
	})
	if err != nil {
		return "EXPORT_UNAVAILABLE"
	}
	if path == "" {
		return "EXPORT_CANCELLED"
	}
	return writePPExportFile(path, ".csv", inventoryCSVWriter(header, rows), func(publish func() string) string {
		if code := a.EquipmentCounters(profile, activation).Code; code != "OK" {
			return code
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if generation != a.ppGeneration {
			return "PROFILE_CHANGED"
		}
		return publish()
	}, a.ppExportFS)
}

func inventoryCSVHeader(columns []string, rows [][]string) []string {
	if len(columns) == 0 || len(columns) > len(inventoryCSVColumns) ||
		len(rows) == 0 || len(rows) > equipment.MaxDevices {
		return nil
	}
	header := make([]string, 0, len(columns))
	seen := make(map[string]bool, len(columns))
	for _, id := range columns {
		label, allowed := inventoryCSVColumns[id]
		if !allowed || seen[id] {
			return nil
		}
		seen[id] = true
		header = append(header, label)
	}
	for _, row := range rows {
		if len(row) != len(header) {
			return nil
		}
		for _, cell := range row {
			if len(cell) > 4096 {
				return nil
			}
		}
	}
	return header
}

func inventoryCSVWriter(header []string, rows [][]string) func(io.Writer) string {
	return func(w io.Writer) string {
		out := csv.NewWriter(w)
		if out.Write(header) != nil {
			return "EXPORT_UNAVAILABLE"
		}
		for _, row := range rows {
			values := make([]string, len(row))
			for i, cell := range row {
				values[i] = ppCSVCell(cell)
			}
			if out.Write(values) != nil {
				return "EXPORT_UNAVAILABLE"
			}
		}
		out.Flush()
		if out.Error() != nil {
			return "EXPORT_UNAVAILABLE"
		}
		return "OK"
	}
}
