package storage

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) RecordCollectorRead(ctx context.Context, company, device, actor string) equipment.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company || s.checkActive() != nil {
		return equipment.Unavailable
	}
	now := equipment.PPTime(time.Now())
	// ignored: no generated row identity is needed to report publication.
	_, err := s.unit.ExecContext(ctx,
		`INSERT INTO device_events(device_id,kind,subject,at,last_at,count,after_value,source)
		 VALUES(?,?,?,?,?,1,?,?)`,
		device, "LIVE_READ_REQUEST", actor, now, now, "Leitura ao vivo solicitada", equipment.EventSourceCollector)
	if err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}
