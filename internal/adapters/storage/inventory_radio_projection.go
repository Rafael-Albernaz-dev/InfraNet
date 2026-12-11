package storage

import (
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
)

const inventoryRadioProjection = `CASE WHEN r.body IS NOT NULL THEN json_object(
	'reading', json_object('family',json_extract(r.body,'$.family'),'network_mode',json_extract(r.body,'$.network_mode'),
	'wireless_mac',json_extract(r.body,'$.wireless_mac'),'observed_at',json_extract(r.body,'$.observed_at'),
	'version',json_extract(r.body,'$.version'),'model',json_extract(r.body,'$.model'),
	'device_uptime',json_extract(r.body,'$.device_uptime'),'metrics',r.body -> '$.metrics',
	'cpu_before_during_after',r.body -> '$.cpu_before_during_after'),
	'client_count',CASE WHEN json_extract(r.body,'$.perspective')='AP'
		THEN COALESCE(json_array_length(r.body,'$.clients'),0) END) END`

func decodeRadioSummary(d *equipment.Device, raw sql.NullString) error {
	if !raw.Valid {
		return nil
	}
	var projection struct {
		Reading equipment.RadioReading `json:"reading"`
		Clients *int                   `json:"client_count"`
	}
	if err := json.Unmarshal([]byte(raw.String), &projection); err != nil {
		return err
	}
	d.RadioSummary = equipment.ProjectRadioSummary(projection.Reading)
	d.RadioSummary.Clients = projection.Clients
	return nil
}
