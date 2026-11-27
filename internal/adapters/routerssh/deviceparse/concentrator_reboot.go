package deviceparse

import (
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

// ConcRebootReason reports a recognized log event only near the boot estimated from uptime.
func ConcRebootReason(resources, clock, events []equipment.PPReadRow) string {
	if len(resources) != 1 || len(clock) != 1 {
		return ""
	}
	boot, bootErr := time.Parse(time.RFC3339Nano, resources[0].Conc.Fields["reboot-at"])
	remoteClock, remoteErr := time.Parse(time.RFC3339Nano, clock[0].Conc.Fields["router-at"])
	localClock, localErr := time.Parse(time.RFC3339Nano, clock[0].Conc.Fields["sampled-at"])
	if bootErr != nil || remoteErr != nil || localErr != nil {
		return ""
	}
	for i := len(events) - 1; i >= 0; i-- {
		fields := events[i].Conc.Fields
		stamp, ok := parseLogEntryTime(fields["time"], remoteClock, remoteClock.Location())
		if !ok || localClock.Add(stamp.Sub(remoteClock)).Sub(boot).Abs() > 2*time.Minute {
			continue
		}
		if reason := rebootReason(fields["message"]); reason != "" {
			return reason
		}
	}
	return ""
}

func rebootReason(raw string) string {
	message := strings.ToLower(raw)
	switch {
	case strings.Contains(message, "probably power outage"):
		return "power-outage"
	case strings.Contains(message, "probably kernel failure"):
		return "kernel-failure"
	case strings.Contains(message, "by watchdog timer"):
		return "watchdog"
	case strings.Contains(message, "without proper shutdown"):
		return "unexpected-shutdown"
	default:
		return ""
	}
}
