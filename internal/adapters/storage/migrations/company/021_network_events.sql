CREATE TABLE network_events (
 id INTEGER PRIMARY KEY,
 kind TEXT NOT NULL CHECK(kind IN ('NO_NETWORK','NO_EDGE_ACCESS','BURST')),
 started_at TEXT NOT NULL,
 ended_at TEXT NOT NULL DEFAULT '',
 devices INTEGER NOT NULL DEFAULT 0,
 members_json TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX network_events_retention ON network_events(started_at);
CREATE INDEX network_events_open ON network_events(kind) WHERE ended_at='';

ALTER TABLE device_pulse_events ADD COLUMN burst_id INTEGER REFERENCES network_events(id) ON DELETE SET NULL;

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
 SELECT '' AS device_id,'' AS subject,kind,started_at,ended_at,'' AS before_value,CAST(devices AS TEXT) AS after_value,'' AS reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id
 FROM network_events;
