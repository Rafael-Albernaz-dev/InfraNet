CREATE TABLE enlace_mac_attempts (
  operation_id TEXT PRIMARY KEY NOT NULL,
  wlan_mac TEXT NOT NULL,
  attempted_at INTEGER NOT NULL,
  result_code TEXT NOT NULL,
  credential_revision INTEGER NOT NULL
);

CREATE INDEX idx_enlace_mac_attempts_mac_time ON enlace_mac_attempts(wlan_mac, attempted_at);
CREATE INDEX idx_enlace_mac_attempts_time ON enlace_mac_attempts(attempted_at);

CREATE TABLE enlace_mac_refusals (
  wlan_mac TEXT PRIMARY KEY NOT NULL,
  credential_id TEXT NOT NULL REFERENCES credentials(id) ON DELETE CASCADE,
  credential_revision INTEGER NOT NULL
);
