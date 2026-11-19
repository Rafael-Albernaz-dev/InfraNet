CREATE TABLE IF NOT EXISTS ppp_secret_removals (
 device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 login TEXT NOT NULL,
 entry_json TEXT NOT NULL,
 missing_at TEXT NOT NULL,
 removed_at TEXT,
 PRIMARY KEY (device_id, login)
);
CREATE INDEX IF NOT EXISTS idx_ppp_secret_removals_removed
 ON ppp_secret_removals(removed_at) WHERE removed_at IS NOT NULL;
