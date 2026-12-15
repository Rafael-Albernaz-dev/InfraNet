package storage

import (
	"context"
	"database/sql"

	"infradesktop/internal/modules/equipment"
)

// Decode the current Registration once per linked AP, before joining the station tuples.
const ppRadioSignalsSQL = `radio_bindings AS MATERIALIZED (
 SELECT login, json_extract(body,'$.cpe_id') AS cpe_id, COALESCE(json_extract(body,'$.ap_id'),'') AS ap_id,
        COALESCE(json_extract(body,'$.mac'),'') AS mac, COALESCE(json_extract(body,'$.interface'),'') AS interface,
        COALESCE(json_extract(body,'$.bssid'),'') AS bssid
 FROM radio_links WHERE concentrator_id=? AND scope='pppoe-active-v1'
), radio_devices AS MATERIALIZED (
 SELECT ap.id, ap.name, ap.active, ap.trashed_at, ap.revision, cr.revision AS credential_revision,
        ap.transport || char(0) || ap.address || char(0) || ap.port || char(0) || ap.fingerprint || char(0) || cr.id AS connection,
        jsonb(rc.body) AS reading
 FROM (SELECT DISTINCT ap_id FROM radio_bindings) ids JOIN devices ap ON ap.id=ids.ap_id
 LEFT JOIN credentials cr ON cr.id=ap.credential_id
 LEFT JOIN radio_current rc ON rc.device_id=ap.id
), radio_readings AS MATERIALIZED (
 SELECT id, name,
  CASE WHEN active=1 AND trashed_at='' AND json_extract(reading,'$.compatible')=1
    AND json_extract(reading,'$.perspective')='AP' AND json_extract(reading,'$.family')='routeros-wireless-v6'
    AND json_extract(reading,'$.revision')=revision AND json_extract(reading,'$.credential_revision')=credential_revision
    AND json_extract(reading,'$.connection')=connection THEN reading END AS reading
 FROM radio_devices
), radio_registrations AS MATERIALIZED (
 SELECT id, name, reading,
  COALESCE(NULLIF(json_extract(reading,'$.registration_at'),''),json_extract(reading,'$.observed_at')) AS at
 FROM radio_readings
), radio_clients AS MATERIALIZED (
 SELECT ar.id, station.key, json_extract(station.value,'$.mac') AS mac,
        json_extract(station.value,'$.interface') AS interface, json_extract(station.value,'$.bssid') AS bssid,
        jsonb_extract(station.value,'$.metrics') AS metrics
 FROM radio_registrations ar
 JOIN json_each(ar.reading,'$.clients') station
   ON julianday(ar.at) BETWEEN julianday('now','-15 minutes') AND julianday('now')
), radio_samples AS MATERIALIZED (
 SELECT id, mac, interface, bssid, ROW_NUMBER() OVER(PARTITION BY id,mac,interface,bssid ORDER BY key) AS position,
  (SELECT json_extract(m.value,'$.value') FROM json_each(metrics) m
   WHERE json_extract(m.value,'$.name')='signal' AND json_extract(m.value,'$.unit')='dBm'
     AND json_extract(m.value,'$.quality')<>'unavailable' LIMIT 1) AS signal_ap,
  (SELECT json_extract(m.value,'$.value') FROM json_each(metrics) m
   WHERE json_extract(m.value,'$.name')='remote_signal' AND json_extract(m.value,'$.unit')='dBm'
     AND json_extract(m.value,'$.quality')<>'unavailable' LIMIT 1) AS signal_cpe
 FROM radio_clients
), radio_signals AS MATERIALIZED (
 SELECT l.login, COALESCE(cpe.id,'') AS cpe_id, COALESCE(cpe.name,'') AS cpe_name,
        COALESCE(ar.name,'') AS ap_name, l.ap_id, l.mac, l.interface, l.bssid, ar.at,
        r.id IS NOT NULL AS seen, r.signal_ap, r.signal_cpe
 FROM radio_bindings l
 LEFT JOIN devices cpe ON cpe.id=l.cpe_id
 LEFT JOIN radio_registrations ar ON ar.id=l.ap_id
 LEFT JOIN radio_samples r ON r.id=l.ap_id AND r.mac=l.mac AND r.interface=l.interface AND r.bssid=l.bssid AND r.position=1
)`

const ppJoinRadioSignals = " LEFT JOIN radio_signals rs ON rs.login=r.login"
const ppSignalProjection = ",'$.ap_station',CASE WHEN rs.ap_id<>'' THEN " +
	"json_object('ap_id',rs.ap_id,'mac',rs.mac,'interface',rs.interface,'bssid',rs.bssid) END," +
	"'$.ap_signal',CASE WHEN rs.ap_id<>'' AND " + ppSessionStateSQL + "<>'OFFLINE' THEN " +
	"json_object('rx',rs.signal_ap,'tx',rs.signal_cpe,'seen',json(CASE WHEN rs.seen THEN 'true' ELSE 'false' END),'at',rs.at) END"

type catalogRadioSignal struct {
	Name, CPEID, CPEName string
	Station              equipment.APStation
	Signal               equipment.APStationSignal
}

func catalogObservationSignals(ctx context.Context, db *sql.DB, device string) (map[string]catalogRadioSignal, equipment.Code) {
	rows, err := db.QueryContext(ctx, "WITH "+ppRadioSignalsSQL+
		" SELECT login,cpe_id,cpe_name,ap_name,ap_id,mac,interface,bssid,COALESCE(at,''),seen,signal_ap,signal_cpe FROM radio_signals", device)
	if err != nil {
		return nil, equipment.Unavailable
	}
	defer rows.Close()
	signals := make(map[string]catalogRadioSignal)
	for rows.Next() {
		var login string
		var row catalogRadioSignal
		s, a := &row.Station, &row.Signal
		if rows.Scan(&login, &row.CPEID, &row.CPEName, &row.Name, &s.AP, &s.MAC, &s.Interface, &s.BSSID, &a.At, &a.Seen, &a.RX, &a.TX) != nil {
			return nil, equipment.Unavailable
		}
		signals[login] = row
	}
	if rows.Err() != nil {
		return nil, equipment.Unavailable
	}
	return signals, equipment.OK
}
