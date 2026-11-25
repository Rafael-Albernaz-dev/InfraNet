package equipment

import "strings"

// DeviceModelLabel keeps the model filter and the linked CPE display consistent.
// A proved family can be displayed when the firmware did not identify its model.
func DeviceModelLabel(d Device) string {
	if d.Result != nil {
		if board := strings.TrimSpace(d.Result.Board); board != "" {
			return board
		}
	}
	if d.RadioSummary == nil {
		return ""
	}
	if model := strings.TrimSpace(d.RadioSummary.Model); model != "" {
		return model
	}
	switch d.RadioSummary.Family {
	case RadioIntelbrasWOM:
		return "Intelbras WOM (família)"
	case RadioAirOSV6:
		return "airOS 6 (família)"
	case RadioRouterOSWirelessV6:
		return "RouterOS Wireless (família)"
	default:
		return ""
	}
}
