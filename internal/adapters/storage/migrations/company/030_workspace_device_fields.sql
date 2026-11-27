ALTER TABLE devices ADD COLUMN note TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN maintenance_until TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN maintenance_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN trashed_at TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN purged_at TEXT NOT NULL DEFAULT '';

ALTER TABLE device_pulse_events ADD COLUMN in_maintenance INTEGER NOT NULL DEFAULT 0;

DROP VIEW IF EXISTS events;
CREATE VIEW events AS
 SELECT device_id,'' AS subject,
  CASE kind
   WHEN 'firmware' THEN 'FIRMWARE'
   WHEN 'identity' THEN 'IDENTITY'
   WHEN 'model' THEN 'MODEL'
   WHEN 'replaced' THEN 'REPLACED'
   ELSE upper(kind)
  END AS kind,
  started_at,ended_at,before_value,after_value,
  CASE WHEN in_maintenance = 1 THEN 'in_maintenance' ELSE '' END AS reason,
  'collector' AS source,'local' AS collector,burst_id,1 AS count
 FROM device_pulse_events
 UNION ALL
 SELECT device_id,name AS subject,
  CASE kind
   WHEN 'reboot' THEN 'REBOOT'
   WHEN 'port_change' THEN 'PORT_CHANGE'
   ELSE upper(kind)
  END AS kind,
  stamp AS started_at,stamp AS ended_at,'' AS before_value,'' AS after_value,'' AS reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id,1 AS count
 FROM device_equipment_events
 UNION ALL
 SELECT device_id,login AS subject,
  CASE kind
   WHEN 'session' THEN 'PPP_SESSION'
   WHEN 'gap' THEN 'COLLECTION_GAP'
   ELSE upper(kind)
  END AS kind,
  connected_at AS started_at,disconnected_at AS ended_at,'' AS before_value,'' AS after_value,reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id,1 AS count
 FROM session_history
 UNION ALL
 SELECT '' AS device_id,'' AS subject,upper(kind) AS kind,started_at,ended_at,'' AS before_value,CAST(devices AS TEXT) AS after_value,reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id,1 AS count
 FROM network_events
 UNION ALL
 SELECT device_id,subject,upper(kind) AS kind,at AS started_at,
  CASE WHEN last_at <> '' THEN last_at ELSE at END AS ended_at,
  before_value,after_value,'' AS reason,
  source,'local' AS collector,NULL AS burst_id,count
 FROM device_events
 UNION ALL
 SELECT device_id,login AS subject,'WALLET_REMOVED' AS kind,removed_at AS started_at,removed_at AS ended_at,'' AS before_value,'' AS after_value,'' AS reason,
  'inferred' AS source,'local' AS collector,NULL AS burst_id,1 AS count
 FROM ppp_secret_removals
 WHERE removed_at IS NOT NULL;
