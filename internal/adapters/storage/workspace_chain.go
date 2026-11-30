package storage

import (
	"context"
	"encoding/json"
	"sort"

	"infradesktop/internal/modules/equipment"
)

// DownstreamDeviceIDs returns all known device IDs below rootID in the computed
// Concentrator -> AP -> CPE chain (from radio_links and pppoe_ap_maps).
func (s *Store) DownstreamDeviceIDs(ctx context.Context, company, rootID string) ([]string, equipment.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s = s.companyLocked(ctx, company)
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	seen := map[string]bool{}
	if err := s.collectLinkDownstream(ctx, rootID, seen); err != nil {
		return nil, equipment.Unavailable
	}
	delete(seen, rootID)
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, equipment.OK
}

func (s *Store) collectLinkDownstream(ctx context.Context, rootID string, seen map[string]bool) error {
	rows, err := s.unit.QueryContext(ctx, "SELECT concentrator_id,body FROM radio_links")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var concID, body string
		if err = rows.Scan(&concID, &body); err != nil {
			return err
		}
		var link struct {
			APID  string `json:"ap_id"`
			CPEID string `json:"cpe_id"`
		}
		if json.Unmarshal([]byte(body), &link) != nil {
			continue
		}
		if concID == rootID {
			if link.APID != "" {
				seen[link.APID] = true
			}
			if link.CPEID != "" {
				seen[link.CPEID] = true
			}
		} else if link.APID == rootID && link.CPEID != "" {
			seen[link.CPEID] = true
		}
	}
	return rows.Err()
}
