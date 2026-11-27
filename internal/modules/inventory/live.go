package inventory

import (
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type LiveReader interface {
	Snapshot(string, time.Time) (map[string]pulse.DeviceReading, bool)
}

func (s *Service) withLive(devices []Device, credentials []equipment.SealedCredential, profile string) []Device {
	var snapshot map[string]pulse.DeviceReading
	if s.Live != nil {
		// ignored: a missing snapshot is equivalent to having no live observations.
		snapshot, _ = s.Live.Snapshot(profile, s.Now())
	}
	revisions := map[string]uint64{}
	for _, c := range credentials {
		revisions[c.Metadata.ID] = c.Metadata.Revision
	}
	for n := range devices {
		d := &devices[n]
		value, exists := snapshot[d.ID]
		credential := revisions[d.CredentialID]
		stamp := pulse.ReadStamp(profile, equipment.PPConnection(*d), d.Revision, credential)
		if CollectionActive(*d) && exists && value.Stamp == stamp {
			d.Live = liveDeviceReading(value)
		}
		d.AccessFailure = deviceAccessFailure(*d, credential)
	}
	return devices
}

func liveDeviceReading(value pulse.DeviceReading) *equipment.LiveReading {
	live := &equipment.LiveReading{Fault: string(value.Fault), At: pulseTime(value.At), FaultAt: pulseTime(value.FaultAt)}
	if value.HasReading {
		cpu, clients, uptime := value.CPU, value.Clients, int64(value.Uptime/time.Second)
		live.CPU, live.Clients, live.UptimeSeconds = &cpu, &clients, &uptime
	}
	return live
}
