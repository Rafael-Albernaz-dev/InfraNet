package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"infradesktop/internal/modules/equipment"
)

// The caller has checked Registration (and WLAN for a manual bind). Resolve
// ownership against current sessions inside the transaction that writes the link.
func reconcileCPEOwner(ctx context.Context, tx *sql.Tx, next equipment.RadioLink, address string, proven bool) equipment.Code {
	if next.Scope != equipment.PPScope {
		return validateCPELinkOwner(ctx, tx, next)
	}
	old, code := relatedCPELinks(ctx, tx, next)
	if code != equipment.OK {
		return code
	}
	var before string
	err := tx.QueryRowContext(ctx, "SELECT login FROM cpe_logins WHERE device_id=?", next.CPE).Scan(&before)
	if err != nil && err != sql.ErrNoRows {
		return equipment.Unavailable
	}
	if before == next.Login {
		before = ""
	}
	stale, before, code := staleCPELinks(old, next, before)
	if code != equipment.OK {
		return code
	}
	if len(stale) == 0 && before == "" {
		return equipment.OK
	}
	if !proven {
		return equipment.Revision
	}
	if code = confirmTransferSession(ctx, tx, next, address); code != equipment.OK {
		return code
	}
	for _, link := range stale {
		pair := equipment.LinkBlock{Concentrator: link.Concentrator, Login: link.Login, CPE: link.CPE}
		if code = deleteCPEPair(ctx, tx, pair); code != equipment.OK {
			return code
		}
	}
	if before == "" {
		before = next.Login
	}
	proof := fmt.Sprintf("%s · Registration do AP %s e caller-id %s", address, lookupDeviceDisplayName(ctx, tx, next.AP), next.MAC)
	if next.Origin != "enlace" {
		proof += " · WLAN conferida"
	}
	return persistEquipmentEvents(ctx, tx, []equipment.EventRow{{DeviceID: next.CPE, Kind: equipment.EventCPETransferred,
		Started: next.At, Before: before, After: next.Login, Subject: proof, Source: equipment.EventSourceCollector}})
}

func confirmTransferSession(ctx context.Context, tx *sql.Tx, next equipment.RadioLink, address string) equipment.Code {
	sessions, code := queryEnlaceSessions(ctx, tx)
	if code != equipment.OK {
		return code
	}
	match, ok := equipment.ProvenCPELogin(address, next.MAC, sessions)
	if !ok || match.Concentrator != next.Concentrator || match.Row.Login != next.Login {
		return equipment.RadioCodeLinkUnconfirmed
	}
	var occupied bool
	const other = "SELECT EXISTS(SELECT 1 FROM devices WHERE role='cpe' AND active=1 AND address=? AND id<>?)"
	if err := tx.QueryRowContext(ctx, other, address, next.CPE).Scan(&occupied); err != nil {
		return equipment.Unavailable
	}
	if occupied {
		return equipment.RadioCodeLinkUnconfirmed
	}
	return equipment.OK
}

func relatedCPELinks(ctx context.Context, tx *sql.Tx, next equipment.RadioLink) ([]equipment.RadioLink, equipment.Code) {
	const query = `SELECT body FROM radio_links WHERE json_extract(body,'$.cpe_id')=? OR (concentrator_id=? AND scope=? AND login=?)`
	rows, err := tx.QueryContext(ctx, query, next.CPE, next.Concentrator, next.Scope, next.Login)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	var links []equipment.RadioLink
	for rows.Next() {
		var body string
		var link equipment.RadioLink
		if rows.Scan(&body) != nil || json.Unmarshal([]byte(body), &link) != nil {
			return nil, equipment.Unavailable
		}
		links = append(links, link)
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return links, equipment.OK
}

func staleCPELinks(old []equipment.RadioLink, next equipment.RadioLink, before string) ([]equipment.RadioLink, string, equipment.Code) {
	var stale []equipment.RadioLink
	for _, link := range old {
		if link.Scope != equipment.PPScope {
			return nil, "", equipment.Revision
		}
		if link.Login != next.Login {
			if before != "" && before != link.Login {
				return nil, "", equipment.Revision
			}
			before = link.Login
		} else if !equipment.AutoTrustConfirmed(link.MAC, next.MAC) {
			// ignored: only a valid stored MAC can prove a change.
			if _, ok := equipment.RadioMAC(link.MAC); !ok {
				return nil, "", equipment.Revision
			}
		} else if link.CPE != next.CPE || link.Concentrator != next.Concentrator || next.Origin == equipment.LinkOriginMAC {
			return nil, "", equipment.Revision
		} else {
			continue
		}
		stale = append(stale, link)
	}
	return stale, before, equipment.OK
}
