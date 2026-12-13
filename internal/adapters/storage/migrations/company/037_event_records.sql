-- Keep the previous writer tables available for rollback. Their triggers project
-- writes into the durable event history in the same transaction as the source.
CREATE TABLE event_records (
 event_id TEXT PRIMARY KEY,
 device_id TEXT NOT NULL DEFAULT '',
 subject_kind TEXT NOT NULL DEFAULT '',
 subject TEXT NOT NULL DEFAULT '',
 type TEXT NOT NULL,
 legacy_kind TEXT NOT NULL,
 rule_version INTEGER NOT NULL DEFAULT 1,
 severity TEXT NOT NULL CHECK (severity IN ('critical','medium','low')),
 severity_reason TEXT NOT NULL DEFAULT '',
 started_at TEXT NOT NULL,
 last_seen_at TEXT NOT NULL DEFAULT '',
 ended_at TEXT NOT NULL DEFAULT '',
 state TEXT NOT NULL CHECK (state IN ('open','closed','point')),
 count INTEGER NOT NULL DEFAULT 1,
 in_maintenance INTEGER NOT NULL DEFAULT 0,
 before_json TEXT,
 after_json TEXT,
 reason_code TEXT NOT NULL DEFAULT '',
 reason_text TEXT NOT NULL DEFAULT '',
 confidence TEXT NOT NULL DEFAULT 'unknown',
 clients INTEGER,
 clients_basis TEXT NOT NULL DEFAULT '',
 parent_id TEXT,
 source TEXT NOT NULL,
 source_key TEXT NOT NULL UNIQUE,
 revision INTEGER NOT NULL DEFAULT 1,
 burst_id INTEGER,
 sort_at TEXT GENERATED ALWAYS AS (COALESCE(NULLIF(ended_at,''),started_at)) VIRTUAL
);
CREATE INDEX event_records_recent ON event_records(sort_at DESC,started_at DESC,event_id DESC);
CREATE INDEX event_records_device_recent ON event_records(device_id,sort_at DESC,started_at DESC,event_id DESC);
CREATE INDEX event_records_kind_recent ON event_records(legacy_kind,sort_at DESC);
CREATE INDEX event_records_retention ON event_records(sort_at) WHERE state<>'open';

CREATE INDEX event_records_port_history ON event_records(device_id,subject,legacy_kind,started_at)
 WHERE subject_kind='port';

CREATE TABLE event_aliases (
 source_key TEXT PRIMARY KEY,
 event_id TEXT NOT NULL REFERENCES event_records(event_id) ON DELETE CASCADE
) WITHOUT ROWID;

CREATE TABLE event_evidence (
 event_id TEXT NOT NULL REFERENCES event_records(event_id) ON DELETE CASCADE,
 at TEXT NOT NULL,
 source TEXT NOT NULL,
 summary TEXT NOT NULL CHECK (length(CAST(summary AS BLOB)) <= 512),
 PRIMARY KEY(event_id,at,source)
) WITHOUT ROWID;

CREATE TABLE event_backfill (
 stream TEXT PRIMARY KEY,
 cursor INTEGER NOT NULL DEFAULT 0,
 done INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;

INSERT INTO event_backfill(stream) VALUES
 ('device_pulse_events'),
 ('device_equipment_events'),
 ('session_history'),
 ('network_events'),
 ('device_events'),
 ('ppp_secret_removals'),
 ('collector_connectivity_events');

-- A rowid is only a traversal cursor. Include the start in a source key so
-- reusing the last rowid after a source-table prune cannot revive an old event.
CREATE VIEW legacy_event_rows(stream,source_row,device_id,subject,kind,started_at,ended_at,
 before_value,after_value,reason,source,burst_id,count,in_maintenance,interval,subject_kind) AS
SELECT 'device_pulse_events',id,device_id,'',upper(kind),started_at,ended_at,before_value,after_value,
  CASE WHEN in_maintenance=1 THEN 'in_maintenance' ELSE '' END,'collector',burst_id,count,in_maintenance,
  upper(kind) IN ('OFFLINE','READ_FAILING'),'' FROM device_pulse_events
 UNION ALL
 SELECT 'device_equipment_events',rowid,device_id,name,upper(kind),stamp,stamp,
  CASE
  WHEN json_extract(row_json,'$.before_port.running')=0 THEN 'Sem link'
  WHEN json_extract(row_json,'$.before_port.speed_bps')>=1000000000 THEN printf('%g Gbps',json_extract(row_json,'$.before_port.speed_bps')/1000000000.0)
  WHEN json_extract(row_json,'$.before_port.speed_bps')>=1000000 THEN printf('%g Mbps',json_extract(row_json,'$.before_port.speed_bps')/1000000.0)
  WHEN json_extract(row_json,'$.before_port.speed_bps')>0 THEN printf('%g kbps',json_extract(row_json,'$.before_port.speed_bps')/1000.0)
  WHEN json_extract(row_json,'$.before_port.running')=1 THEN 'Com link' ELSE '' END,
  CASE
  WHEN json_extract(row_json,'$.port.running')=0 THEN 'Sem link'
  WHEN json_extract(row_json,'$.port.speed_bps')>=1000000000 THEN printf('%g Gbps',json_extract(row_json,'$.port.speed_bps')/1000000000.0)
  WHEN json_extract(row_json,'$.port.speed_bps')>=1000000 THEN printf('%g Mbps',json_extract(row_json,'$.port.speed_bps')/1000000.0)
  WHEN json_extract(row_json,'$.port.speed_bps')>0 THEN printf('%g kbps',json_extract(row_json,'$.port.speed_bps')/1000.0)
  WHEN json_extract(row_json,'$.port.running')=1 THEN 'Com link' ELSE '' END,'','collector',NULL,1,0,0,
  CASE WHEN kind='port_change' THEN 'port' ELSE '' END FROM device_equipment_events
 UNION ALL
 SELECT 'session_history',id,device_id,login,'PPP_SESSION',connected_at,disconnected_at,
  '','',reason,'collector',NULL,1,0,0,'client'
 FROM session_history WHERE kind='session' AND disconnected_at<>''
 UNION ALL
 SELECT 'network_events',id,'','',upper(kind),started_at,ended_at,'',CAST(devices AS TEXT),
  reason,'collector',NULL,1,0,1,'' FROM network_events
 UNION ALL
 SELECT 'device_events',rowid,CASE WHEN kind='STORAGE_LIMIT' THEN '' ELSE device_id END,
  subject,upper(kind),at,
  CASE WHEN kind='PORT_DOWN' THEN COALESCE(
   (SELECT u.at FROM device_events u WHERE u.device_id=e.device_id AND u.subject=e.subject
    AND u.kind='PORT_UP' AND u.at>e.at ORDER BY u.at LIMIT 1),'')
   ELSE COALESCE(NULLIF(last_at,''),at) END,
  before_value,after_value,'',source,NULL,count,0,kind='PORT_DOWN',
  CASE WHEN kind IN ('PORT_DOWN','PORT_UP','PORT_SPEED','PORT_COLLISION') THEN 'port'
       WHEN kind='AP_CHANGED' THEN 'client'
       WHEN kind LIKE 'CPE_%' THEN 'cpe'
       WHEN kind='STORAGE_LIMIT' THEN 'resource'
       ELSE '' END FROM device_events e
 UNION ALL
 SELECT 'ppp_secret_removals',rowid,device_id,login,'WALLET_REMOVED',removed_at,removed_at,
  '','','','inferred',NULL,1,0,0,'client' FROM ppp_secret_removals WHERE removed_at IS NOT NULL
 UNION ALL
 SELECT 'collector_connectivity_events',id,'','',kind,started_at,ended_at,
  '','','','collector',NULL,1,0,1,'' FROM collector_connectivity_events;

CREATE VIEW event_record_candidates AS
WITH context AS (
 SELECT r.*,r.stream||':'||r.source_row||':'||r.started_at AS source_key,
  COALESCE(ir.role,rr.role,d.role,'') AS role,
  CASE WHEN kind='OFFLINE' AND COALESCE(ir.role,rr.role,d.role)='ap' THEN
   (SELECT s.clients FROM ap_client_samples s
    WHERE s.device_id=r.device_id AND s.at<=r.started_at
    AND s.at>=strftime('%Y-%m-%dT%H:%M:%SZ',r.started_at,'-10 minutes')
    ORDER BY s.at DESC LIMIT 1)
  WHEN kind='AP_CLIENTS_LOST' AND before_value GLOB '[0-9]*' AND after_value GLOB '[0-9]*'
   THEN max(0, CAST(before_value AS INTEGER)-CAST(after_value AS INTEGER))
  END AS clients
 FROM legacy_event_rows r
 LEFT JOIN devices d ON d.id=r.device_id
 LEFT JOIN device_inventory_roles ir ON ir.device_id=r.device_id
 LEFT JOIN device_radio_roles rr ON rr.device_id=r.device_id
), classified AS (
 SELECT *,
 CASE
 WHEN in_maintenance=1 THEN 'Manutenção programada'
 WHEN kind='OFFLINE' AND role IN ('edge','concentrator') THEN 'Equipamento essencial fora'
 WHEN kind='OFFLINE' AND clients>0 THEN 'Ponto de acesso fora com clientes conectados'
 WHEN kind IN ('NO_NETWORK','NO_EDGE_ACCESS','EDGE_NO_RESPONSE','GATEWAY_NO_RESPONSE')
  THEN 'Conectividade do coletor indisponível'
 WHEN kind='AP_CLIENTS_LOST' AND clients>=5 AND clients*2>=CAST(before_value AS INTEGER)
  THEN 'Ponto de acesso perdeu pelo menos metade dos clientes'
 WHEN kind='BURST' AND CAST(after_value AS INTEGER)>=3 THEN 'Três ou mais equipamentos fora'
 WHEN kind IN ('OFFLINE','BURST','PORT_DOWN','PORT_SPEED','PORT_CHANGE','PORT_COLLISION','VPN_DOWN','REBOOT',
  'REPLACED','READ_FAILING','CPE_AUTH_REFUSED','AP_CLIENTS_LOST','STORAGE_LIMIT',
  'RADIUS_FALLBACK','POWER_REBOOT','LOGIN_FAILURE') THEN 'Impacto operacional'
 ELSE 'Evento informativo'
 END AS impact
 FROM context
)
SELECT stream,source_row,source_key AS event_id,device_id,subject_kind,subject,
 CASE kind
  WHEN 'OFFLINE' THEN 'device.offline'
  WHEN 'ONLINE' THEN 'device.online'
  WHEN 'PORT_SPEED' THEN 'port.speed_changed'
  WHEN 'PORT_CHANGE' THEN 'port.changed'
  WHEN 'PORT_DOWN' THEN 'port.down'
  WHEN 'PORT_UP' THEN 'port.up'
  WHEN 'PPP_SESSION' THEN 'client.disconnected'
  ELSE replace(lower(kind),'_','.')
 END AS type,
 kind AS legacy_kind,
 CASE WHEN impact IN ('Manutenção programada','Evento informativo') THEN 'low'
  WHEN impact='Impacto operacional' THEN 'medium' ELSE 'critical' END AS severity,
 CASE WHEN impact<>'Impacto operacional' THEN impact
  WHEN kind='OFFLINE' THEN 'O equipamento parou de responder.'
  WHEN kind='READ_FAILING' THEN 'O equipamento responde, mas o coletor não consegue ler os dados.'
  WHEN kind='PORT_DOWN' THEN 'A porta perdeu o link e o tráfego por ela foi interrompido.'
  WHEN kind='PORT_SPEED' THEN 'A velocidade negociada pela porta mudou, o que pode afetar o tráfego.'
  WHEN kind='PORT_COLLISION' THEN 'Foram registradas colisões que podem afetar o tráfego da porta.'
  WHEN kind='AP_CLIENTS_LOST' THEN 'O ponto de acesso perdeu clientes que estavam associados.'
  WHEN kind='BURST' THEN 'Mais de um equipamento deixou de responder em um intervalo curto.'
  WHEN kind='LOGIN_FAILURE' THEN 'O equipamento registrou uma falha de autenticação.'
  ELSE 'A alteração observada pode afetar a operação do equipamento.'
 END AS severity_reason,started_at,
 CASE WHEN kind='ONLINE' THEN started_at ELSE COALESCE(NULLIF(ended_at,''),started_at) END AS last_seen_at,
 CASE WHEN kind='ONLINE' THEN started_at ELSE ended_at END AS ended_at,
 CASE WHEN interval=0 THEN 'point' WHEN ended_at='' THEN 'open' ELSE 'closed' END AS state,
 count,in_maintenance,
 CASE WHEN before_value<>'' THEN json_quote(before_value) END AS before_json,
 CASE WHEN after_value<>'' THEN json_quote(after_value) END AS after_json,
 reason AS reason_code,
 CASE reason WHEN 'vpn_down' THEN 'A VPN local estava desligada.'
  WHEN 'local_offline' THEN 'O coletor estava sem conexão de rede.'
  WHEN 'gateway_silent' THEN 'O gateway do coletor não respondeu.'
  ELSE '' END AS reason_text,
 CASE WHEN reason IN ('vpn_down','local_offline','gateway_silent') THEN 'confirmed' ELSE 'unknown' END AS confidence,
 clients,CASE WHEN clients IS NOT NULL THEN 'estimated' ELSE '' END AS clients_basis,
 source,source_key,burst_id
FROM classified;

-- Merge positive matches only: same device, same port, same speed change in two
-- observations. An UP at the speed-change timestamp supplies evidence for that change.
CREATE VIEW event_port_rates AS
SELECT event_id,source_key,device_id,subject,legacy_kind,started_at,
 CAST(json_extract(before_json,'$') AS REAL) *
  CASE WHEN upper(before_json) GLOB '*G*' THEN 1000 WHEN upper(before_json) GLOB '*K*' THEN 0.001 ELSE 1 END AS prev,
 CAST(json_extract(after_json,'$') AS REAL) *
  CASE WHEN upper(after_json) GLOB '*G*' THEN 1000 WHEN upper(after_json) GLOB '*K*' THEN 0.001 ELSE 1 END AS next
FROM event_records WHERE subject_kind='port' AND legacy_kind IN ('PORT_SPEED','PORT_CHANGE','PORT_UP');

CREATE VIEW event_port_duplicates AS
SELECT other.source_key, other.event_id AS duplicate, change.event_id AS canonical
FROM event_port_rates other JOIN event_port_rates change
 ON change.device_id=other.device_id AND change.subject=other.subject AND change.legacy_kind='PORT_SPEED'
WHERE other.next>0 AND change.next=other.next AND (
 (other.legacy_kind='PORT_UP' AND other.started_at=change.started_at)
 OR (other.legacy_kind='PORT_CHANGE' AND other.prev>0 AND change.prev=other.prev
  AND abs(unixepoch(other.started_at)-unixepoch(change.started_at))<=30)
);

CREATE TRIGGER event_aliases_merge AFTER INSERT ON event_aliases BEGIN
 INSERT INTO event_evidence(event_id,at,source,summary)
 SELECT NEW.event_id,at,source,summary FROM event_evidence WHERE event_id=NEW.source_key
 ON CONFLICT(event_id,at,source) DO NOTHING;
 DELETE FROM event_records WHERE source_key=NEW.source_key;
END;

CREATE VIEW event_record_ingest AS SELECT stream,source_row FROM legacy_event_rows WHERE 0;
CREATE TRIGGER event_record_ingest_insert INSTEAD OF INSERT ON event_record_ingest BEGIN
 INSERT INTO event_records(
 event_id,device_id,subject_kind,subject,type,legacy_kind,severity,severity_reason,
 started_at,last_seen_at,ended_at,state,count,in_maintenance,before_json,after_json,
 reason_code,reason_text,confidence,clients,clients_basis,source,source_key,burst_id)
 SELECT
 event_id,device_id,subject_kind,subject,type,legacy_kind,severity,severity_reason,
 started_at,last_seen_at,ended_at,state,count,in_maintenance,before_json,after_json,
 reason_code,reason_text,confidence,clients,clients_basis,source,source_key,burst_id
 FROM event_record_candidates c WHERE stream=NEW.stream AND source_row=NEW.source_row
 AND NOT EXISTS (SELECT 1 FROM event_aliases a WHERE a.source_key=c.source_key)
 ON CONFLICT(source_key) DO UPDATE SET
  last_seen_at=excluded.last_seen_at,ended_at=excluded.ended_at,state=excluded.state,
  count=excluded.count,reason_code=excluded.reason_code,reason_text=excluded.reason_text,
  confidence=excluded.confidence,burst_id=excluded.burst_id,
  after_json=excluded.after_json,revision=event_records.revision+1,
  severity=CASE WHEN excluded.legacy_kind='BURST' THEN excluded.severity ELSE event_records.severity END,
  severity_reason=CASE WHEN excluded.legacy_kind='BURST' THEN excluded.severity_reason ELSE event_records.severity_reason END
 WHERE event_records.last_seen_at<>excluded.last_seen_at OR event_records.state<>excluded.state
 OR event_records.count<>excluded.count OR event_records.reason_code<>excluded.reason_code
 OR event_records.burst_id IS NOT excluded.burst_id OR event_records.after_json IS NOT excluded.after_json;

 INSERT INTO event_evidence(event_id,at,source,summary)
 SELECT r.event_id,r.started_at,r.source,substr(
  CASE WHEN r.before_json IS NOT NULL AND r.after_json IS NOT NULL
   THEN json_extract(r.before_json,'$')||' → '||json_extract(r.after_json,'$')
   ELSE COALESCE(json_extract(r.after_json,'$'),NULLIF(r.reason_code,''),r.legacy_kind)
  END,1,128)
 FROM event_records r JOIN legacy_event_rows l
  ON r.source_key=l.stream||':'||l.source_row||':'||l.started_at
 WHERE l.stream=NEW.stream AND l.source_row=NEW.source_row
 ON CONFLICT(event_id,at,source) DO NOTHING;
END;
CREATE VIEW event_port_ingest AS SELECT stream,source_row FROM legacy_event_rows WHERE 0;
CREATE TRIGGER event_port_ingest_insert INSTEAD OF INSERT ON event_port_ingest BEGIN
 INSERT INTO event_aliases(source_key,event_id)
 SELECT d.source_key,MIN(d.canonical)
 FROM event_port_duplicates d JOIN legacy_event_rows l
 WHERE NEW.stream IN ('device_events','device_equipment_events')
 AND l.stream=NEW.stream AND l.source_row=NEW.source_row AND l.subject_kind='port'
 AND (d.duplicate=l.stream||':'||l.source_row||':'||l.started_at
   OR d.canonical=l.stream||':'||l.source_row||':'||l.started_at)
 GROUP BY d.source_key HAVING COUNT(*)=1
 ON CONFLICT(source_key) DO NOTHING;
END;

CREATE TRIGGER event_records_device_pulse_events_insert AFTER INSERT ON device_pulse_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('device_pulse_events',NEW.rowid);
END;

CREATE TRIGGER event_records_device_pulse_events_update AFTER UPDATE ON device_pulse_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('device_pulse_events',NEW.rowid);
END;

CREATE TRIGGER event_records_device_equipment_events_insert AFTER INSERT ON device_equipment_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('device_equipment_events',NEW.rowid);
 INSERT INTO event_port_ingest(stream,source_row)
 SELECT 'device_equipment_events',NEW.rowid WHERE NEW.kind IN ('port_change','PORT_DOWN','PORT_SPEED','PORT_UP');
END;

-- Session observations prepare the history INSERT for every active login.
-- Use a narrow trigger program so an open session never plans the event union.
CREATE VIEW event_session_drop AS
 SELECT id AS source_row,device_id,login,connected_at,disconnected_at,reason FROM session_history WHERE 0;
CREATE TRIGGER event_session_drop_insert INSTEAD OF INSERT ON event_session_drop BEGIN
 INSERT INTO event_records(event_id,device_id,subject_kind,subject,type,legacy_kind,severity,severity_reason,
  started_at,last_seen_at,ended_at,state,reason_code,source,source_key)
 VALUES('session_history:'||NEW.source_row||':'||NEW.connected_at,NEW.device_id,'client',NEW.login,
  'client.disconnected','PPP_SESSION','low','Evento informativo',NEW.connected_at,NEW.disconnected_at,
  NEW.disconnected_at,'point',NEW.reason,'collector','session_history:'||NEW.source_row||':'||NEW.connected_at)
 ON CONFLICT(source_key) DO UPDATE SET last_seen_at=excluded.last_seen_at,ended_at=excluded.ended_at,
  reason_code=excluded.reason_code,revision=event_records.revision+1
 WHERE event_records.ended_at<>excluded.ended_at OR event_records.reason_code<>excluded.reason_code;

 INSERT INTO event_evidence(event_id,at,source,summary)
 VALUES('session_history:'||NEW.source_row||':'||NEW.connected_at,NEW.disconnected_at,'collector',
  substr(COALESCE(NULLIF(NEW.reason,''),'Queda PPPoE'),1,128))
 ON CONFLICT(event_id,at,source) DO UPDATE SET summary=excluded.summary;
END;

CREATE TRIGGER event_records_session_history_insert AFTER INSERT ON session_history
WHEN NEW.kind='session' AND NEW.disconnected_at<>'' BEGIN
 INSERT INTO event_session_drop VALUES(NEW.id,NEW.device_id,NEW.login,NEW.connected_at,NEW.disconnected_at,NEW.reason);
END;

CREATE TRIGGER event_records_session_history_update AFTER UPDATE OF disconnected_at,reason ON session_history
WHEN NEW.kind='session' AND NEW.disconnected_at<>'' BEGIN
 INSERT INTO event_session_drop VALUES(NEW.id,NEW.device_id,NEW.login,NEW.connected_at,NEW.disconnected_at,NEW.reason);
END;
CREATE TRIGGER event_records_network_events_insert AFTER INSERT ON network_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('network_events',NEW.rowid);
END;

-- The one-off legacy cleanup remains repeatable even after the projection is installed.
CREATE TRIGGER event_records_network_events_cleanup AFTER DELETE ON network_events
WHEN OLD.kind='BURST' OR (OLD.kind IN ('NO_NETWORK','NO_EDGE_ACCESS') AND OLD.ended_at<>'' AND
 (julianday(OLD.ended_at)-julianday(OLD.started_at))*86400.0<20.0) BEGIN
 DELETE FROM event_records WHERE source_key='network_events:'||OLD.id||':'||OLD.started_at;
END;

CREATE TRIGGER event_records_network_events_update AFTER UPDATE ON network_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('network_events',NEW.rowid);
END;

CREATE TRIGGER event_records_device_events_insert AFTER INSERT ON device_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('device_events',NEW.rowid);
 INSERT INTO event_port_ingest(stream,source_row)
 SELECT 'device_events',NEW.rowid WHERE NEW.kind IN ('port_change','PORT_DOWN','PORT_SPEED','PORT_UP');
 UPDATE event_records SET ended_at=NEW.at,last_seen_at=NEW.at,state='closed',revision=revision+1
 WHERE NEW.kind='PORT_UP' AND subject_kind='port' AND device_id=NEW.device_id AND subject=NEW.subject
 AND legacy_kind='PORT_DOWN' AND state='open' AND started_at<NEW.at;
END;

CREATE TRIGGER event_records_device_events_update AFTER UPDATE ON device_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('device_events',NEW.rowid);
 INSERT INTO event_port_ingest(stream,source_row)
 SELECT 'device_events',NEW.rowid WHERE NEW.kind IN ('port_change','PORT_DOWN','PORT_SPEED','PORT_UP');
 UPDATE event_records SET ended_at=NEW.at,last_seen_at=NEW.at,state='closed',revision=revision+1
 WHERE NEW.kind='PORT_UP' AND subject_kind='port' AND device_id=NEW.device_id AND subject=NEW.subject
 AND legacy_kind='PORT_DOWN' AND state='open' AND started_at<NEW.at;
END;

CREATE TRIGGER event_records_ppp_secret_removals_insert AFTER INSERT ON ppp_secret_removals BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('ppp_secret_removals',NEW.rowid);
END;

CREATE TRIGGER event_records_ppp_secret_removals_update AFTER UPDATE ON ppp_secret_removals BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('ppp_secret_removals',NEW.rowid);
END;

CREATE TRIGGER event_records_collector_connectivity_events_insert AFTER INSERT ON collector_connectivity_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('collector_connectivity_events',NEW.rowid);
END;

CREATE TRIGGER event_records_collector_connectivity_events_update AFTER UPDATE ON collector_connectivity_events BEGIN
 INSERT INTO event_record_ingest(stream,source_row) VALUES('collector_connectivity_events',NEW.rowid);
END;

DROP VIEW events;
CREATE VIEW stored_events AS
SELECT device_id,subject,legacy_kind AS kind,started_at,ended_at,
 COALESCE(json_extract(before_json,'$'),'') AS before_value,
 COALESCE(json_extract(after_json,'$'),'') AS after_value,
 reason_code AS reason,source,'local' AS collector,burst_id,count,
 event_id,type,severity,severity_reason,state,clients,clients_basis,subject_kind,
 last_seen_at,sort_at,reason_text,confidence
FROM event_records;

CREATE VIEW events AS
SELECT * FROM stored_events
UNION ALL
SELECT device_id,subject,legacy_kind,started_at,ended_at,
 COALESCE(json_extract(before_json,'$'),''),COALESCE(json_extract(after_json,'$'),''),
 reason_code,source,'local',burst_id,count,
 event_id,type,severity,severity_reason,state,clients,clients_basis,subject_kind,last_seen_at,
 COALESCE(NULLIF(ended_at,''),started_at),reason_text,confidence
FROM event_record_candidates c
WHERE EXISTS (SELECT 1 FROM event_backfill WHERE done=0)
 AND EXISTS (SELECT 1 FROM event_backfill b WHERE b.stream=c.stream AND b.done=0 AND c.source_row>b.cursor)
 AND NOT EXISTS (SELECT 1 FROM event_records r WHERE r.source_key=c.source_key)
 AND NOT EXISTS (SELECT 1 FROM event_aliases a WHERE a.source_key=c.source_key);
