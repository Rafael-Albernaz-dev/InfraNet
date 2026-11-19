ALTER TABLE network_events ADD COLUMN reason TEXT NOT NULL DEFAULT '';

DROP VIEW IF EXISTS events;
CREATE VIEW events AS
 SELECT device_id,'' AS subject,kind,started_at,ended_at,before_value,after_value,'' AS reason,
  'collector' AS source,'local' AS collector,burst_id
 FROM device_pulse_events
 UNION ALL
 SELECT device_id,name AS subject,kind,stamp AS started_at,stamp AS ended_at,'' AS before_value,'' AS after_value,'' AS reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM device_equipment_events
 UNION ALL
 SELECT device_id,login AS subject,kind,connected_at AS started_at,disconnected_at AS ended_at,'' AS before_value,'' AS after_value,reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM session_history
 UNION ALL
 SELECT '' AS device_id,'' AS subject,kind,started_at,ended_at,'' AS before_value,CAST(devices AS TEXT) AS after_value,reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM network_events;
