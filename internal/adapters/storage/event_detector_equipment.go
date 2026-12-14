package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"infradesktop/internal/modules/equipment"
)

const detectorPortQuery = `WITH logged AS MATERIALIZED (
	SELECT device_id,subject,at FROM device_events WHERE kind='PORT_DOWN' AND at BETWEEN :from AND :to
	), observed AS (
	SELECT e.device_id,e.name,e.stamp
	FROM device_equipment_events e WHERE e.at BETWEEN :fromUnix AND :toUnix AND e.kind='port_change'
	AND json_extract(e.row_json,'$.before_port.running')=1 AND json_extract(e.row_json,'$.port.running')=0
	AND NOT EXISTS(SELECT 1 FROM device_equipment_events boot WHERE boot.device_id=e.device_id
		AND boot.stamp=e.stamp AND boot.kind='reboot')
	AND NOT EXISTS(SELECT 1 FROM logged l WHERE l.device_id=e.device_id AND l.subject=e.name
		AND abs(unixepoch(l.at)-unixepoch(e.stamp))<=30)
	)
	SELECT device_id,subject,at FROM logged UNION ALL SELECT * FROM observed`

func (r *detectorRound) loadPorts(ctx context.Context, tx *sql.Tx) error {
	from := r.now.Add(-15 * time.Minute)
	args := []any{sql.Named("from", equipment.PPTime(from)), sql.Named("to", equipment.PPTime(r.now)),
		sql.Named("fromUnix", from.Unix()), sql.Named("toUnix", r.now.Unix())}
	facts := make(detectorFacts)
	if err := detectorRows(ctx, tx, detectorPortQuery, args, func(rows *sql.Rows) error {
		var dev, port, stamp string
		if err := rows.Scan(&dev, &port, &stamp); err != nil {
			return err
		}
		facts.record(portFlapping, dev, port, detectorTime(stamp), "Queda de link registrada.")
		return nil
	}); err != nil {
		return err
	}
	r.evaluateFacts(portFlapping, facts, 10*time.Minute, 15*time.Minute)
	return nil
}

type apDetectorSample struct {
	at             time.Time
	clients, limit int
}

const apDetectorQuery = `SELECT s.device_id,s.at,s.clients,COALESCE(json_extract(p.body,'$.warning'),?)
	FROM ap_client_samples s LEFT JOIN radio_profiles p ON p.device_id=s.device_id
	WHERE s.at BETWEEN ? AND ? ORDER BY s.device_id,s.at DESC`

func (r *detectorRound) loadAPs(ctx context.Context, tx *sql.Tx) error {
	defaultProfile := defaultRadioProfile("")
	args := []any{defaultProfile.Warning, equipment.PPTime(r.now.Add(-7 * time.Minute)), equipment.PPTime(r.now)}
	samples := map[string][]apDetectorSample{}
	if err := detectorRows(ctx, tx, apDetectorQuery, args, func(rows *sql.Rows) error {
		var id, stamp string
		var v apDetectorSample
		if err := rows.Scan(&id, &stamp, &v.clients, &v.limit); err != nil {
			return err
		}
		v.at = detectorTime(stamp)
		samples[id] = append(samples[id], v)
		return nil
	}); err != nil {
		return err
	}
	for device, list := range samples {
		if !list[0].at.Before(r.now.Add(-2 * time.Minute)) {
			r.evaluateEmptySector(device, list)
			r.evaluateFullAP(device, list)
		}
	}
	return nil
}

func (r *detectorRound) evaluateEmptySector(device string, list []apDetectorSample) {
	current := list[0]
	v := detectorSignal{rule: emptySector, device: device, last: current.at, clear: current.clients > 0}
	if current.clients == 0 && len(list) >= 3 && list[1].clients == 0 {
		for i := 2; i < len(list); i++ {
			if current.at.Sub(list[i].at) > 2*time.Minute {
				break
			}
			if list[i].clients > 0 {
				v.first, v.raise, v.count = list[i-1].at, true, 2
				v.proof = []detectorProof{{list[i].at, fmt.Sprintf("%d clientes antes da queda.", list[i].clients)},
					{list[i-1].at, "Primeira leitura com zero clientes."}, {current.at, "Segunda leitura com zero clientes."}}
				break
			}
		}
	}
	if v.raise || v.clear {
		r.add(v)
	}
}

func (r *detectorRound) evaluateFullAP(device string, list []apDetectorSample) {
	current := list[0]
	if current.limit < 1 {
		return
	}
	above, n, oldest := current.clients >= current.limit, 1, current.at
	for i := 1; i < len(list); i++ {
		v := list[i]
		if (v.clients >= current.limit) != above || oldest.Sub(v.at) > 2*time.Minute {
			break
		}
		n++
		oldest = v.at
		if n >= 3 && current.at.Sub(oldest) >= measurementWindow {
			r.add(detectorSignal{rule: fullAP, device: device, first: oldest, last: current.at, count: n, raise: above, clear: !above,
				proof: []detectorProof{{current.at, fmt.Sprintf("%d clientes. Limite do painel: %d.", current.clients, current.limit)}}})
			break
		}
	}
}

func (r *detectorRound) loadConfigChanges(ctx context.Context, tx *sql.Tx) error {
	const query = `WITH versions AS (
	SELECT id,device_id,created_at,stamp,added,removed,
		LAG(stamp) OVER(PARTITION BY device_id,format ORDER BY created_at,rowid) AS previous
	FROM config_versions WHERE created_at<=?
	)
	SELECT id,device_id,created_at,added,removed FROM versions
	WHERE stamp<>previous AND (added>0 OR removed>0)
	AND NOT EXISTS(SELECT 1 FROM event_records WHERE source_key='detector:config:'||versions.id)`
	return detectorRows(ctx, tx, query, []any{equipment.PPTime(r.now)}, func(rows *sql.Rows) error {
		var id, device, stamp string
		var added, removed int
		if err := rows.Scan(&id, &device, &stamp, &added, &removed); err != nil {
			return err
		}
		at := detectorTime(stamp)
		r.add(detectorSignal{rule: configChanged, device: device, instance: id, first: at, last: at, count: 1, point: true,
			proof: []detectorProof{{at, fmt.Sprintf("%d linhas adicionadas e %d removidas na versão sanitizada.", added, removed)}}})
		return nil
	})
}
