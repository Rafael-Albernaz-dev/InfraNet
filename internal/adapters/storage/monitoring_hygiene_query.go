package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"infradesktop/internal/modules/equipment"
)

func (s monitoringQuery) monitoringHygieneRows(
	ctx context.Context, deviceID string,
) ([]equipment.PPReadRow, equipment.Code) {
	var raw string
	query := "SELECT o.meta_json FROM pppoe_observations o " +
		"JOIN pppoe_current c ON c.observation_id=o.id WHERE c.device_id=?"
	err := s.QueryRowContext(ctx, query, deviceID).Scan(&raw)
	if err == sql.ErrNoRows {
		return []equipment.PPReadRow{
			{Kind: "availability", Name: "higiene", Value: "unavailable"},
		}, equipment.OK
	}
	if err != nil {
		return nil, equipment.Unavailable
	}
	var o equipment.PPObservation
	if json.Unmarshal([]byte(raw), &o) != nil {
		return nil, equipment.Unavailable
	}
	disabled, unknown, ok := s.countSecretHygiene(ctx, o.ID)
	if !ok {
		return nil, equipment.Unavailable
	}
	return []equipment.PPReadRow{
		{
			Kind: "hygiene",
			Name: "ONLINE com secret local desativado",
			Used: &disabled,
			Size: &unknown,
			At:   o.Provenance.Ended,
		},
		{Kind: "availability", Name: "Secrets sem sessão", Value: "unavailable"},
	}, equipment.OK
}

func (s monitoringQuery) countSecretHygiene(
	ctx context.Context, observationID string,
) (uint64, uint64, bool) {
	q, err := s.QueryContext(
		ctx, "SELECT row_json FROM pppoe_row_values WHERE observation_id=?", observationID,
	)
	if err != nil {
		return 0, 0, false
	}
	defer q.Close()
	var disabled, unknown uint64
	for q.Next() {
		var body string
		var r equipment.PPRow
		if q.Scan(&body) != nil || json.Unmarshal([]byte(body), &r) != nil {
			return 0, 0, false
		}
		if r.State == "OFFLINE" {
			continue
		}
		if r.Context == nil || r.Context.SecretState == "" || r.Context.SecretState == "unavailable" {
			unknown++
		} else if r.Context.SecretState == "disabled" {
			disabled++
		}
	}
	if q.Err() != nil {
		return 0, 0, false
	}
	return disabled, unknown, true
}
