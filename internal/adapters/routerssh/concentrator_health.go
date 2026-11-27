package routerssh

import (
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

type poeCapability struct {
	revision uint64
	present  bool
}

func (r *Registry) observeEthernetPoE(device equipment.Device, rows []equipment.PPReadRow) {
	if r == nil {
		return
	}
	entry := r.entryFor(registryDeviceKey(device))
	if entry == nil {
		return
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	entry.poe = poeCapability{revision: device.Revision}
	for _, row := range rows {
		if row.Kind == "ethernet" && row.Conc.Fields["poe-out"] != "" {
			entry.poe.present = true
			return
		}
	}
}

func (r *Registry) hasEthernetPoE(device equipment.Device) bool {
	if r == nil {
		return false
	}
	entry := r.entryFor(registryDeviceKey(device))
	if entry == nil {
		return false
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.poe.revision == device.Revision && entry.poe.present
}

func readPoESensors(conn *ppConnection, result *equipment.PPReadResult) equipment.Code {
	rows, code := readInventoryCommand(conn, deviceparse.ConcInventoryCommand("poe"))
	if code != equipment.OK {
		return code
	}
	for _, row := range rows {
		for _, metric := range []string{"status", "voltage", "current", "power"} {
			value := row.Conc.Fields["poe-out-"+metric]
			if value == "" {
				continue
			}
			name := "poe-" + row.Conc.Fields["name"] + "-" + metric
			fields := map[string]string{"name": name, "value": value}
			result.Rows = append(result.Rows, inventoryReadRow("health-v7", fields))
		}
	}
	return equipment.OK
}

func readRebootReason(conn *ppConnection, result *equipment.PPReadResult) {
	log, code := readInventoryCommand(conn, deviceparse.ConcInventoryCommand("reboot-log"))
	if code != equipment.OK || len(log) == 0 {
		return
	}
	resources := supplementalRebootRows(conn, "resources", "/system resource print")
	clock := supplementalRebootRows(conn, "clock", "/system clock print")
	if reason := deviceparse.ConcRebootReason(resources, clock, log); reason != "" {
		result.Rows = append(result.Rows, inventoryReadRow("reboot", map[string]string{
			"at": resources[0].Conc.Fields["reboot-at"], "reason": reason,
		}))
	}
}

func supplementalRebootRows(conn *ppConnection, name, command string) []equipment.PPReadRow {
	raw, code := conn.run(command)
	if code != equipment.OK || strings.TrimSpace(raw) == "" {
		return nil
	}
	rows, code := deviceparse.ParseConcentratorOutput(name, raw, time.Now())
	if code != equipment.OK {
		return nil
	}
	return rows
}
