CREATE TABLE IF NOT EXISTS atlas_link (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  collector_id TEXT NOT NULL,
  key_id TEXT NOT NULL,
  account_name TEXT NOT NULL,
  endpoint TEXT NOT NULL,
  sealed_private_key BLOB NOT NULL,
  sequence INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL DEFAULT 'VINCULADO',
  linked_at TEXT NOT NULL DEFAULT '',
  linked_by TEXT NOT NULL DEFAULT '',
  state_since TEXT NOT NULL DEFAULT '',
  next_attempt_at TEXT NOT NULL DEFAULT '',
  last_call_at TEXT NOT NULL DEFAULT '',
  last_status_code INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  last_inventory_hash TEXT NOT NULL DEFAULT '',
  last_inventory_at TEXT NOT NULL DEFAULT '',
  last_inventory_count INTEGER NOT NULL DEFAULT 0,
  last_sessions_at TEXT NOT NULL DEFAULT '',
  last_sessions_count INTEGER NOT NULL DEFAULT 0,
  last_events_at TEXT NOT NULL DEFAULT '',
  last_event_ids TEXT NOT NULL DEFAULT '',
  live_read_not_found INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS atlas_outbox_snapshots (
  kind TEXT PRIMARY KEY CHECK (kind IN ('sessions', 'inventory')),
  snapshot_id TEXT NOT NULL,
  observed_at TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS atlas_outbox_events (
  event_id TEXT PRIMARY KEY,
  started_at TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_atlas_outbox_events_started ON atlas_outbox_events(started_at);

CREATE TABLE IF NOT EXISTS atlas_outbox_session_changes (
  change_id TEXT PRIMARY KEY,
  at TEXT NOT NULL,
  payload_json TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_atlas_outbox_changes_at ON atlas_outbox_session_changes(at);

CREATE TABLE IF NOT EXISTS atlas_outbox_live_reads (
  request_id TEXT PRIMARY KEY,
  payload_json TEXT NOT NULL,
  created_at TEXT NOT NULL
);
