package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/equipment"
)

// InheritEnlaceCPEGroups applies the same rule to links saved before the group was set.
func (s *Store) InheritEnlaceCPEGroups(ctx context.Context, company string, links []equipment.RadioLink) equipment.Code {
	return s.ppWriteEquipment(ctx, company, func(tx *sql.Tx) equipment.Code {
		for _, link := range links {
			if code := inheritCPEGroup(ctx, tx, link); code != equipment.OK {
				return code
			}
		}
		return equipment.OK
	})
}

func inheritCPEGroup(ctx context.Context, tx *sql.Tx, link equipment.RadioLink) equipment.Code {
	if link.Scope != equipment.PPScope || link.At == "" {
		return equipment.OK
	}
	const query = `
UPDATE devices AS cpe SET group_id=ap.group_id
FROM radio_links AS l
JOIN devices AS concentrator ON concentrator.id=l.concentrator_id
JOIN devices AS ap ON ap.id=json_extract(l.body,'$.ap_id')
JOIN device_groups AS g ON g.id=ap.group_id
WHERE l.concentrator_id=? AND l.scope=? AND l.login=? AND json_extract(l.body,'$.confirmed_at')=?
  AND ap.id=? AND ap.active=1 AND ap.role='ap' AND concentrator.active=1 AND concentrator.role='concentrator'
  AND cpe.id=? AND cpe.id=json_extract(l.body,'$.cpe_id') AND cpe.active=1 AND cpe.role='cpe' AND cpe.group_id=''
`
	// ignored: zero updates also cover a link or group that changed since the round started.
	if _, err := tx.ExecContext(ctx, query, link.Concentrator, link.Scope, link.Login, link.At, link.AP, link.CPE); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}
