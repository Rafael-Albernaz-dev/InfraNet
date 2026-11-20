CREATE TABLE IF NOT EXISTS ppp_log_reasons (
 device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 login TEXT NOT NULL,
 at TEXT NOT NULL,
 reason TEXT NOT NULL,
 session_id INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY (device_id, login, at)
);
CREATE INDEX IF NOT EXISTS idx_ppp_log_reasons_at ON ppp_log_reasons(at);

CREATE TABLE IF NOT EXISTS device_events (
 device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 kind TEXT NOT NULL,
 subject TEXT NOT NULL,
 at TEXT NOT NULL,
 before_value TEXT NOT NULL DEFAULT '',
 after_value TEXT NOT NULL DEFAULT '',
 source TEXT NOT NULL,
 PRIMARY KEY (device_id, kind, subject, at)
);
CREATE INDEX IF NOT EXISTS idx_device_events_at ON device_events(at);

CREATE TABLE IF NOT EXISTS ap_client_samples (
 device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 at TEXT NOT NULL,
 clients INTEGER NOT NULL,
 PRIMARY KEY (device_id, at)
);

ALTER TABLE device_identity_checkpoint ADD COLUMN serial TEXT NOT NULL DEFAULT '';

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
  started_at,ended_at,before_value,after_value,'' AS reason,
  'collector' AS source,'local' AS collector,burst_id
 FROM device_pulse_events
 UNION ALL
 SELECT device_id,name AS subject,
  CASE kind
   WHEN 'reboot' THEN 'REBOOT'
   WHEN 'port_change' THEN 'PORT_CHANGE'
   ELSE upper(kind)
  END AS kind,
  stamp AS started_at,stamp AS ended_at,'' AS before_value,'' AS after_value,'' AS reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM device_equipment_events
 UNION ALL
 SELECT device_id,login AS subject,
  CASE kind
   WHEN 'session' THEN 'PPP_SESSION'
   WHEN 'gap' THEN 'COLLECTION_GAP'
   ELSE upper(kind)
  END AS kind,
  connected_at AS started_at,disconnected_at AS ended_at,'' AS before_value,'' AS after_value,reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM session_history
 UNION ALL
 SELECT '' AS device_id,'' AS subject,upper(kind) AS kind,started_at,ended_at,'' AS before_value,CAST(devices AS TEXT) AS after_value,reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM network_events
 UNION ALL
 SELECT device_id,subject,upper(kind) AS kind,at AS started_at,at AS ended_at,before_value,after_value,'' AS reason,
  source,'local' AS collector,NULL AS burst_id
 FROM device_events
 UNION ALL
 SELECT device_id,login AS subject,'WALLET_REMOVED' AS kind,removed_at AS started_at,removed_at AS ended_at,'' AS before_value,'' AS after_value,'' AS reason,
  'inferred' AS source,'local' AS collector,NULL AS burst_id
 FROM ppp_secret_removals
 WHERE removed_at IS NOT NULL;
