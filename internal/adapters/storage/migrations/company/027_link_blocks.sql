CREATE TABLE IF NOT EXISTS cpe_link_blocks (
  concentrator_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  login TEXT NOT NULL,
  cpe_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  PRIMARY KEY(concentrator_id,login,cpe_id)
);

CREATE TABLE IF NOT EXISTS cpe_auth_refusals (
  device_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  credential_id TEXT NOT NULL REFERENCES credentials(id) ON DELETE CASCADE,
  credential_revision INTEGER NOT NULL,
  PRIMARY KEY(device_id,credential_id,credential_revision)
);
