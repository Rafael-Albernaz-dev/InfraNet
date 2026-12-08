CREATE TABLE monitoring_device_buckets (
 device_id       TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 resolution      INTEGER NOT NULL CHECK(resolution IN (10,60,300,3600)),
 bucket          INTEGER NOT NULL,
 gap             INTEGER NOT NULL DEFAULT 0 CHECK(gap IN (0,1)),
 drop_seen       INTEGER NOT NULL DEFAULT 0 CHECK(drop_seen IN (0,1)),
 sessions_min    INTEGER, sessions_sum INTEGER, sessions_max INTEGER, sessions_last INTEGER,
 sessions_n      INTEGER NOT NULL DEFAULT 0,
 cpu_min_x10     INTEGER, cpu_sum_x10  INTEGER, cpu_max_x10  INTEGER, cpu_n  INTEGER NOT NULL DEFAULT 0,
 mem_min_x10     INTEGER, mem_sum_x10  INTEGER, mem_max_x10  INTEGER, mem_n  INTEGER NOT NULL DEFAULT 0,
 temp_min_x10    INTEGER, temp_sum_x10 INTEGER, temp_max_x10 INTEGER, temp_n INTEGER NOT NULL DEFAULT 0,
 volt_min_x10    INTEGER, volt_sum_x10 INTEGER, volt_max_x10 INTEGER, volt_n INTEGER NOT NULL DEFAULT 0,
 ping_min_x10    INTEGER, ping_sum_x10 INTEGER, ping_max_x10 INTEGER,
 ping_probes     INTEGER NOT NULL DEFAULT 0,
 ping_replies    INTEGER NOT NULL DEFAULT 0,
 sig_min_x10     INTEGER, sig_sum_x10  INTEGER, sig_max_x10  INTEGER, sig_n   INTEGER NOT NULL DEFAULT 0,
 noise_min_x10   INTEGER, noise_sum_x10 INTEGER, noise_max_x10 INTEGER, noise_n INTEGER NOT NULL DEFAULT 0,
 ccq_min_x10     INTEGER, ccq_sum_x10  INTEGER, ccq_max_x10  INTEGER, ccq_n   INTEGER NOT NULL DEFAULT 0,
 ap_tp_min_kbps  INTEGER, ap_tp_sum_kbps  INTEGER, ap_tp_max_kbps  INTEGER, ap_tp_n  INTEGER NOT NULL DEFAULT 0,
 ap_cap_min_kbps INTEGER, ap_cap_sum_kbps INTEGER, ap_cap_max_kbps INTEGER, ap_cap_n INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY (device_id, resolution, bucket)
) WITHOUT ROWID;
CREATE INDEX monitoring_device_buckets_gc ON monitoring_device_buckets(resolution, bucket);

CREATE TABLE monitoring_interfaces (
 id             INTEGER PRIMARY KEY AUTOINCREMENT,
 device_id      TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 name           TEXT NOT NULL CHECK(length(CAST(name AS BLOB)) BETWEEN 1 AND 128),
 kind           TEXT NOT NULL DEFAULT '',
 speed_bps      INTEGER,
 is_uplink      INTEGER NOT NULL DEFAULT 0 CHECK(is_uplink IN (0,1)),
 running        INTEGER CHECK(running IN (0,1)),
 disabled       INTEGER CHECK(disabled IN (0,1)),
 last_rx_bytes  INTEGER, last_tx_bytes  INTEGER,
 last_rx_errors INTEGER, last_tx_errors INTEGER,
 last_link_up   TEXT NOT NULL DEFAULT '',
 last_uptime_ns INTEGER NOT NULL DEFAULT 0,
 last_at        INTEGER NOT NULL DEFAULT 0,
 UNIQUE(device_id, name)
);
CREATE INDEX monitoring_interfaces_device ON monitoring_interfaces(device_id);

CREATE TABLE monitoring_interface_buckets (
 iface_id     INTEGER NOT NULL REFERENCES monitoring_interfaces(id) ON DELETE CASCADE,
 resolution   INTEGER NOT NULL CHECK(resolution IN (10,60,300,3600)),
 bucket       INTEGER NOT NULL,
 rx_min_kbps  INTEGER, rx_sum_kbps INTEGER, rx_max_kbps INTEGER, rx_last_kbps INTEGER,
 tx_min_kbps  INTEGER, tx_sum_kbps INTEGER, tx_max_kbps INTEGER, tx_last_kbps INTEGER,
 samples      INTEGER NOT NULL DEFAULT 0,
 rx_errors    INTEGER NOT NULL DEFAULT 0,
 tx_errors    INTEGER NOT NULL DEFAULT 0,
 gap          INTEGER NOT NULL DEFAULT 0 CHECK(gap IN (0,1)),
 PRIMARY KEY (iface_id, resolution, bucket)
) WITHOUT ROWID;
CREATE INDEX monitoring_interface_buckets_gc ON monitoring_interface_buckets(resolution, bucket);

CREATE TABLE monitoring_ap_clients (
 device_id       TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 iface_name      TEXT NOT NULL,
 mac             TEXT NOT NULL,
 last_at         INTEGER NOT NULL,
 last_uptime_sec INTEGER NOT NULL DEFAULT 0,
 last_tx_bytes   INTEGER, last_rx_bytes INTEGER,
 rate_kbps       INTEGER, peak_24h_kbps INTEGER, peak_at INTEGER NOT NULL DEFAULT 0,
 tx_mod_kbps     INTEGER, rx_mod_kbps   INTEGER,
 signal_x10      INTEGER, ccq_x10       INTEGER,
 airtime_pct_x10 INTEGER,
 PRIMARY KEY (device_id, iface_name, mac)
) WITHOUT ROWID;
CREATE INDEX monitoring_ap_clients_seen ON monitoring_ap_clients(last_at);

CREATE TABLE monitoring_series_limits (
 singleton   INTEGER PRIMARY KEY CHECK(singleton=1),
 pruned_at   INTEGER NOT NULL DEFAULT 0,
 pruned_rows INTEGER NOT NULL DEFAULT 0,
 oldest_kept INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO monitoring_series_limits(singleton, pruned_at, pruned_rows, oldest_kept) VALUES(1, 0, 0, 0);

-- Backfill last 7 days: hourly rows first (never truncated), then 48h minute rows.
INSERT OR IGNORE INTO monitoring_device_buckets (
 device_id, resolution, bucket, gap, drop_seen,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n,
 cpu_min_x10, cpu_sum_x10, cpu_max_x10, cpu_n,
 mem_min_x10, mem_sum_x10, mem_max_x10, mem_n,
 temp_min_x10, temp_sum_x10, temp_max_x10, temp_n,
 volt_min_x10, volt_sum_x10, volt_max_x10, volt_n
)
SELECT
 device_id,
 resolution,
 bucket,
 gap,
 drop_seen,
 min_online,
 CASE WHEN last_online IS NOT NULL THEN last_online ELSE min_online END,
 max_online,
 last_online,
 CASE WHEN last_online IS NOT NULL OR min_online IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.cpu') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.cpu') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.cpu') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL
  THEN CAST(ROUND((CAST(json_extract(health_json,'$.total_memory') - json_extract(health_json,'$.free_memory') AS REAL) * 1000.0) / json_extract(health_json,'$.total_memory')) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL
  THEN CAST(ROUND((CAST(json_extract(health_json,'$.total_memory') - json_extract(health_json,'$.free_memory') AS REAL) * 1000.0) / json_extract(health_json,'$.total_memory')) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL
  THEN CAST(ROUND((CAST(json_extract(health_json,'$.total_memory') - json_extract(health_json,'$.free_memory') AS REAL) * 1000.0) / json_extract(health_json,'$.total_memory')) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.temperature') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.temperature') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.temperature') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.voltage') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.voltage') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.voltage') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL THEN 1 ELSE 0 END
FROM device_monitoring_points
WHERE resolution = 3600 AND bucket >= CAST(strftime('%s','now') AS INTEGER) - 604800;

INSERT OR IGNORE INTO monitoring_device_buckets (
 device_id, resolution, bucket, gap, drop_seen,
 sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n,
 cpu_min_x10, cpu_sum_x10, cpu_max_x10, cpu_n,
 mem_min_x10, mem_sum_x10, mem_max_x10, mem_n,
 temp_min_x10, temp_sum_x10, temp_max_x10, temp_n,
 volt_min_x10, volt_sum_x10, volt_max_x10, volt_n
)
SELECT
 device_id,
 resolution,
 bucket,
 gap,
 drop_seen,
 min_online,
 CASE WHEN last_online IS NOT NULL THEN last_online ELSE min_online END,
 max_online,
 last_online,
 CASE WHEN last_online IS NOT NULL OR min_online IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.cpu') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.cpu') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.cpu') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.cpu') IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL
  THEN CAST(ROUND((CAST(json_extract(health_json,'$.total_memory') - json_extract(health_json,'$.free_memory') AS REAL) * 1000.0) / json_extract(health_json,'$.total_memory')) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL
  THEN CAST(ROUND((CAST(json_extract(health_json,'$.total_memory') - json_extract(health_json,'$.free_memory') AS REAL) * 1000.0) / json_extract(health_json,'$.total_memory')) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL
  THEN CAST(ROUND((CAST(json_extract(health_json,'$.total_memory') - json_extract(health_json,'$.free_memory') AS REAL) * 1000.0) / json_extract(health_json,'$.total_memory')) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.total_memory') > 0 AND json_extract(health_json,'$.free_memory') IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.temperature') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.temperature') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.temperature') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.temperature') IS NOT NULL THEN 1 ELSE 0 END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.voltage') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.voltage') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL
  THEN CAST(ROUND(json_extract(health_json,'$.voltage') * 10) AS INTEGER) END,
 CASE WHEN health_json <> '' AND json_valid(health_json) AND json_extract(health_json,'$.voltage') IS NOT NULL THEN 1 ELSE 0 END
FROM device_monitoring_points
WHERE resolution = 60 AND bucket >= CAST(strftime('%s','now') AS INTEGER) - 172800
ORDER BY bucket DESC
LIMIT 250000;

INSERT OR IGNORE INTO monitoring_device_buckets (
 device_id, resolution, bucket, sessions_min, sessions_sum, sessions_max, sessions_last, sessions_n
)
SELECT
 device_id,
 60,
 (CAST(strftime('%s', at) AS INTEGER) / 60) * 60,
 min(clients),
 sum(clients),
 max(clients),
 max(clients),
 count(*)
FROM ap_client_samples
WHERE CAST(strftime('%s', at) AS INTEGER) >= CAST(strftime('%s','now') AS INTEGER) - 604800
GROUP BY device_id, (CAST(strftime('%s', at) AS INTEGER) / 60) * 60
ORDER BY 3 DESC
LIMIT 200000;
