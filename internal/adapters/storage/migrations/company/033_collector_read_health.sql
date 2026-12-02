ALTER TABLE device_pulse_events ADD COLUMN count INTEGER NOT NULL DEFAULT 1;
CREATE INDEX device_pulse_events_open_read_failing ON device_pulse_events(device_id) WHERE kind='READ_FAILING' AND ended_at='';

CREATE TABLE collector_read_attempts (
 device_id TEXT NOT NULL,
 at_unix INTEGER NOT NULL,
 success INTEGER NOT NULL CHECK(success IN (0,1)),
 fault TEXT NOT NULL DEFAULT '',
 duration_ms INTEGER NOT NULL DEFAULT 0,
 credential_rev INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX collector_read_attempts_device_at ON collector_read_attempts(device_id, at_unix);
CREATE INDEX collector_read_attempts_at ON collector_read_attempts(at_unix, device_id, duration_ms);

CREATE TABLE collector_read_state (
 device_id TEXT PRIMARY KEY,
 consecutive_failures INTEGER NOT NULL DEFAULT 0,
 last_success_at TEXT NOT NULL DEFAULT '',
 last_fault TEXT NOT NULL DEFAULT '',
 last_fault_at TEXT NOT NULL DEFAULT '',
 refused_cred_rev INTEGER NOT NULL DEFAULT 0,
 refused_fault TEXT NOT NULL DEFAULT ''
) WITHOUT ROWID;

CREATE TABLE collector_sample_buckets (
 kind TEXT NOT NULL CHECK(kind IN ('ping','metric')),
 bucket INTEGER NOT NULL,
 device_id TEXT NOT NULL,
 found INTEGER NOT NULL DEFAULT 0,
 successes INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(kind,bucket,device_id)
) WITHOUT ROWID;

INSERT INTO collector_sample_buckets(kind,bucket,device_id,found,successes)
 SELECT kind,(at_bucket/900)*900,device_id,COUNT(*),COALESCE(SUM(success),0)
 FROM collector_samples
 GROUP BY kind,(at_bucket/900)*900,device_id;

CREATE TRIGGER collector_samples_buckets_ai AFTER INSERT ON collector_samples BEGIN
 INSERT INTO collector_sample_buckets(kind,bucket,device_id,found,successes)
 VALUES(NEW.kind,(NEW.at_bucket/900)*900,NEW.device_id,1,NEW.success)
 ON CONFLICT(kind,bucket,device_id) DO UPDATE SET
  found=found+1,successes=successes+excluded.successes;
END;

CREATE TABLE collector_read_attempt_hourly (
 hour_bucket INTEGER NOT NULL,
 device_id TEXT NOT NULL,
 max_duration_ms INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(hour_bucket,device_id)
) WITHOUT ROWID;

CREATE TABLE collector_read_fault_hourly (
 hour_bucket INTEGER NOT NULL,
 device_id TEXT NOT NULL,
 fault TEXT NOT NULL,
 fail_count INTEGER NOT NULL DEFAULT 0,
 last_at_unix INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(hour_bucket,device_id,fault)
) WITHOUT ROWID;

CREATE TRIGGER collector_read_attempts_hourly_ai AFTER INSERT ON collector_read_attempts BEGIN
 INSERT INTO collector_read_attempt_hourly(hour_bucket,device_id,max_duration_ms)
 VALUES((NEW.at_unix/3600)*3600,NEW.device_id,NEW.duration_ms)
 ON CONFLICT(hour_bucket,device_id) DO UPDATE SET
  max_duration_ms=MAX(max_duration_ms,excluded.max_duration_ms);
END;

CREATE TRIGGER collector_read_faults_hourly_ai AFTER INSERT ON collector_read_attempts
WHEN NEW.success = 0 AND NEW.fault <> '' BEGIN
 INSERT INTO collector_read_fault_hourly(hour_bucket,device_id,fault,fail_count,last_at_unix)
 VALUES((NEW.at_unix/3600)*3600,NEW.device_id,NEW.fault,1,NEW.at_unix)
 ON CONFLICT(hour_bucket,device_id,fault) DO UPDATE SET
  fail_count=fail_count+1,last_at_unix=MAX(last_at_unix,excluded.last_at_unix);
END;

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
  'collector' AS source,'local' AS collector,burst_id,count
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
 WHERE removed_at IS NOT NULL
 UNION ALL
 SELECT '' AS device_id,'' AS subject,kind,started_at,ended_at,'' AS before_value,'' AS after_value,'' AS reason,
  'collector' AS source,'local' AS collector,NULL AS burst_id,1 AS count
 FROM collector_connectivity_events;
