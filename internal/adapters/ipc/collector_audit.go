package ipc

import (
	"context"
	"log"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func (s *Server) recordCollectorRead(ctx context.Context, uid uint32, q Request, owner string, r Response) {
	if s.collector == nil || q.machineID == "" || r.Code != foundation.OK {
		return
	}
	device := collectorReadDevice(q)
	if device == "" {
		return
	}
	name, machine := s.account.Actor(ctx, uid, accessCommand(q, owner, access.Branding{}))
	if name == "" || machine == "" {
		return
	}
	if c := s.collectorTransfer.store.RecordCollectorRead(ctx, q.Profile, device, name+" · "+machine); c != equipment.OK {
		log.Printf("collector live read audit code=%s", c)
	}
}

func collectorReadDevice(q Request) string {
	switch q.Op {
	case "pppoe.read-start":
		if q.PPPoE != nil && (q.PPPoE.Scope == string(equipment.RadioLive) || q.PPPoE.Scope == "traffic") {
			return q.PPPoE.DeviceID
		}
	case "radio.start":
		if q.Radio != nil && q.Radio.Bind == nil {
			return q.Radio.DeviceID
		}
	case "device.query-start":
		if q.Equipment != nil {
			return q.Equipment.ID
		}
	}
	return ""
}
