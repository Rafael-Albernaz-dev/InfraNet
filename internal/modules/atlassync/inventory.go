package atlassync

import (
	"infradesktop/internal/modules/equipment"
	"sort"
	"strings"
	"time"
)

func buildInventory(data SourceData, san *Sanitizer) ([]EquipmentItem, []GroupItem, []LinkItem, string) {
	items := make([]EquipmentItem, 0, len(data.Devices))
	validIDs := make(map[string]bool, len(data.Devices))
	var latestRead time.Time
	for _, rec := range data.Devices {
		if rec.Device.TrashedAt != "" {
			continue
		}
		item, readAt := buildEquipmentItem(rec, san)
		items = append(items, item)
		validIDs[item.ID] = true
		if readAt.After(latestRead) {
			latestRead = readAt
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	groups := buildGroups(data.Groups, san)
	links := buildLinks(data.RadioLinks, data.InterfaceAPs, validIDs)
	return items, groups, links, formatTimeOrEmpty(latestRead)
}

func buildEquipmentItem(rec DeviceRecord, san *Sanitizer) (EquipmentItem, time.Time) {
	d := rec.Device
	name := d.Name
	if strings.TrimSpace(name) == "" {
		name = d.Identity
	}
	var groupID *string
	if strings.TrimSpace(d.GroupID) != "" {
		g := d.GroupID
		groupID = &g
	}
	var maintUntil *string
	if d.Maintenance != nil {
		maintUntil = normalizeTimestampPtr(d.Maintenance.Until)
	}
	lastReadPtr, lastReadTime := latestDeviceRead(d)
	return EquipmentItem{
		ID:               d.ID,
		Name:             san.Sanitize(name),
		Kind:             MapEquipmentKind(rec.RadioRole, rec.BaseRole, rec.InventoryRole, d.Role),
		Vendor:           san.Sanitize(deriveVendor(rec)),
		Model:            san.Sanitize(deriveModel(d)),
		Firmware:         san.Sanitize(deriveFirmware(d)),
		GroupID:          groupID,
		State:            deriveEquipmentState(rec),
		MaintenanceUntil: maintUntil,
		LastReadAt:       lastReadPtr,
	}, lastReadTime
}

func MapEquipmentKind(radioRole, baseRole, inventoryRole, fallback equipment.Role) EquipmentKind {
	if radioRole == equipment.RolePTP {
		return KindPTP
	}
	if kind, ok := mapBaseRole(baseRole); ok {
		return kind
	}
	if kind, ok := mapInventoryRole(inventoryRole); ok {
		return kind
	}
	if fallback == equipment.RolePTP {
		return KindPTP
	}
	if kind, ok := mapBaseRole(fallback); ok {
		return kind
	}
	if kind, ok := mapInventoryRole(fallback); ok {
		return kind
	}
	return KindUnknown
}

func mapBaseRole(r equipment.Role) (EquipmentKind, bool) {
	switch r {
	case equipment.RoleConcentrator:
		return KindConcentrator, true
	case equipment.RoleAP:
		return KindAP, true
	case equipment.RoleCPE:
		return KindCPE, true
	default:
		return "", false
	}
}

func mapInventoryRole(r equipment.Role) (EquipmentKind, bool) {
	switch r {
	case equipment.RoleEdge:
		return KindRouter, true
	case equipment.RoleSwitch:
		return KindSwitch, true
	case equipment.RoleStation:
		return KindCPE, true
	case equipment.RolePowerMonitor, equipment.RoleUPS, equipment.RoleRectifier,
		equipment.RoleSolarController, equipment.RoleBatteryMonitor:
		return KindOther, true
	default:
		return "", false
	}
}

func deriveEquipmentState(rec DeviceRecord) EquipmentState {
	if !rec.Device.Active {
		return EquipmentUnknown
	}
	raw := ""
	if rec.Device.Pulse != nil && rec.Device.Pulse.State != "" {
		raw = rec.Device.Pulse.State
	} else {
		raw = rec.PresenceState
	}
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case string(EquipmentOnline):
		return EquipmentOnline
	case string(EquipmentOffline):
		return EquipmentOffline
	default:
		return EquipmentUnknown
	}
}

func deriveVendor(rec DeviceRecord) string {
	if v := strings.TrimSpace(rec.Manufacturer); v != "" {
		return normalizeVendor(v)
	}
	if rec.Device.RadioSummary != nil && strings.TrimSpace(string(rec.Device.RadioSummary.Family)) != "" {
		return normalizeVendor(string(rec.Device.RadioSummary.Family))
	}
	if rec.Device.Result != nil && strings.TrimSpace(rec.Device.Result.Family) != "" {
		return normalizeVendor(rec.Device.Result.Family)
	}
	return ""
}

func normalizeVendor(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "mikrotik", "routeros":
		return "MikroTik"
	case "ubiquiti", "ubnt", "airos":
		return "Ubiquiti"
	case "intelbras", "wom":
		return "Intelbras"
	default:
		return strings.TrimSpace(raw)
	}
}

func deriveModel(d equipment.Device) string {
	if strings.TrimSpace(d.ModelLabel) != "" {
		return strings.TrimSpace(d.ModelLabel)
	}
	if d.RadioSummary != nil && strings.TrimSpace(d.RadioSummary.Model) != "" {
		return strings.TrimSpace(d.RadioSummary.Model)
	}
	if d.Result != nil && strings.TrimSpace(d.Result.Board) != "" {
		return strings.TrimSpace(d.Result.Board)
	}
	return ""
}

func deriveFirmware(d equipment.Device) string {
	if d.RadioSummary != nil && strings.TrimSpace(d.RadioSummary.Version) != "" {
		return strings.TrimSpace(d.RadioSummary.Version)
	}
	if d.Result != nil && strings.TrimSpace(d.Result.Version) != "" {
		return strings.TrimSpace(d.Result.Version)
	}
	return ""
}

func latestDeviceRead(d equipment.Device) (*string, time.Time) {
	candidates := []string{d.MonitoringAt}
	if d.Live != nil {
		candidates = append(candidates, d.Live.At)
	}
	if d.Result != nil {
		candidates = append(candidates, d.Result.At)
	}
	if d.RadioSummary != nil {
		candidates = append(candidates, d.RadioSummary.At)
	}
	if d.PPPoE != nil {
		candidates = append(candidates, d.PPPoE.At)
	}
	if d.Pulse != nil {
		candidates = append(candidates, d.Pulse.LastReply, d.Pulse.CheckedAt)
	}
	var latest time.Time
	for _, raw := range candidates {
		if ts, ok := parseTimestamp(raw); ok && ts.After(latest) {
			latest = ts
		}
	}
	if latest.IsZero() {
		return nil, time.Time{}
	}
	formatted := formatUTC(latest)
	return &formatted, latest
}

func buildGroups(groups []equipment.Group, san *Sanitizer) []GroupItem {
	out := make([]GroupItem, 0, len(groups))
	for _, g := range groups {
		var parentID *string
		if strings.TrimSpace(g.Parent) != "" {
			p := g.Parent
			parentID = &p
		}
		out = append(out, GroupItem{
			ID:       g.ID,
			ParentID: parentID,
			Name:     san.Sanitize(g.Name),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func buildLinks(
	radioLinks []equipment.RadioLink, ifaceAPs []equipment.InterfaceAPs, validIDs map[string]bool,
) []LinkItem {
	seen := make(map[string]bool)
	out := make([]LinkItem, 0)
	add := func(childID, parentID string) {
		if childID == "" || parentID == "" || childID == parentID {
			return
		}
		if !validIDs[childID] || !validIDs[parentID] {
			return
		}
		key := childID + "\x00" + parentID
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, LinkItem{ChildID: childID, ParentID: parentID, Origin: OriginInferred})
	}
	for _, l := range radioLinks {
		add(l.CPE, l.AP)
	}
	for _, ia := range ifaceAPs {
		for _, apID := range ia.APs {
			add(apID, ia.Concentrator)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ParentID != out[j].ParentID {
			return out[i].ParentID < out[j].ParentID
		}
		return out[i].ChildID < out[j].ChildID
	})
	return out
}
