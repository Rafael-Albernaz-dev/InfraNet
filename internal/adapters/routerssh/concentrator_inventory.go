package routerssh

import (
	"log"
	"sort"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func readInventoryCommand(conn *ppConnection, command deviceparse.ConcentratorCommand) ([]equipment.PPReadRow, equipment.Code) {
	out, code := conn.run(command.Text)
	if code != equipment.OK {
		return nil, code
	}
	return deviceparse.ParseConcentratorOutput(command.Name, out, time.Now())
}

func collectConcentratorInventory(conn *ppConnection, result *equipment.PPReadResult, major string) equipment.Code {
	for _, command := range deviceparse.ConcCommandsForScope(result.Scope, major) {
		rows, code := readInventoryCommand(conn, command)
		if code != equipment.OK {
			if recordUnavailableInventory(result, command.Name, code) {
				continue
			}
			return code
		}
		result.Rows = append(result.Rows, rows...)
	}
	if result.Scope == equipment.ConcPhysical && hasSFPEthernet(result.Rows) {
		rows, code := readInventoryCommand(conn, deviceparse.ConcInventoryCommand("sfp"))
		if code != equipment.OK {
			return code
		}
		result.Rows = append(result.Rows, rows...)
	}
	return equipment.OK
}

func recordUnavailableInventory(result *equipment.PPReadResult, name string, code equipment.Code) bool {
	switch name {
	case "dhcp6-bindings", "switch-ports", "switch-vlans", "switch-hosts", "resource-pci", "resource-usb", "resource-irq",
		"resource-cores", "ssh-private":
	default:
		return false
	}
	if result.Availability == nil {
		result.Availability = map[string]string{}
	}
	if code == equipment.CollectorDefect && (name == "dhcp6-bindings" || strings.HasPrefix(name, "switch-")) {
		code = equipment.RadioCodeUnsupported
	}
	result.Availability[name] = string(code)
	return true
}

func hasSFPEthernet(rows []equipment.PPReadRow) bool {
	for _, row := range rows {
		if strings.HasPrefix(strings.ToLower(row.Conc.Fields["default-name"]), "sfp") {
			return true
		}
	}
	return false
}

type firewallLoad struct {
	revision uint64
	next     int
	count    int
	samples  [30]int
	slow     bool
}

func (r *Registry) recordFirewallLoad(device equipment.Device, start, end *uint64) bool {
	if r == nil {
		return false
	}
	entry := r.entryFor(registryDeviceKey(device))
	if entry == nil {
		return false
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.firewall.revision != device.Revision {
		entry.firewall = firewallLoad{revision: device.Revision}
	}
	if start != nil && end != nil {
		entry.firewall.record(int(*end) - int(*start))
	}
	return entry.firewall.slow
}

func (l *firewallLoad) record(delta int) {
	if l.slow {
		return
	}
	l.samples[l.next] = delta
	l.next = (l.next + 1) % len(l.samples)
	l.count = min(l.count+1, len(l.samples))
	if l.count < len(l.samples) {
		return
	}
	total := 0
	for _, sample := range l.samples {
		total += sample
	}
	ranked := l.samples
	sort.Ints(ranked[:])
	l.slow = total > 2*l.count || ranked[(95*l.count+99)/100-1] > 5
}

func isFirewallCounterScope(scope string) bool {
	switch scope {
	case equipment.ConcFirewallFilter, equipment.ConcFirewallNAT, equipment.ConcFirewallMangle:
		return true
	default:
		return false
	}
}

func (a Adapter) collectFirewall(
	conn *ppConnection, device equipment.Device, scope string, origin time.Time,
) (*equipment.PPReadResult, equipment.Code) {
	result := newConcentratorRead(scope, "", origin)
	commands := deviceparse.ConcCommandsForScope(scope, "")
	raw, code := conn.run(commands[0].Text)
	if code != equipment.OK {
		log.Printf("concentrator firewall failed scope=%s stage=ssh code=%s", scope, code)
		return nil, code
	}
	rows, cpu, code := deviceparse.ParseConcentratorFirewallSample(commands[0].Name, raw)
	if code != equipment.OK {
		log.Printf("concentrator firewall failed scope=%s stage=%s code=%s bytes=%d", scope, cpu.FailedAt, code, len(raw))
		return nil, code
	}
	result.Rows = rows
	result.Cost.CPUStart, result.Cost.CPUEnd = cpu.Before, cpu.After
	if a.Registry.recordFirewallLoad(device, result.Cost.CPUStart, result.Cost.CPUEnd) {
		result.Availability = map[string]string{"cadence": "10s"}
	}
	return finishConcentratorRead(conn, result, origin)
}
