CREATE TABLE ap_map_revision (
  singleton INTEGER PRIMARY KEY CHECK (singleton=1),
  revision INTEGER NOT NULL CHECK (revision>0)
);
INSERT INTO ap_map_revision VALUES (1,1);

CREATE TRIGGER ap_map_revision_insert AFTER INSERT ON ppp_interface_aps
BEGIN
  UPDATE ap_map_revision SET revision=revision+1 WHERE singleton=1;
END;

CREATE TRIGGER ap_map_revision_delete AFTER DELETE ON ppp_interface_aps
BEGIN
  UPDATE ap_map_revision SET revision=revision+1 WHERE singleton=1;
END;

CREATE TRIGGER ap_map_revision_update AFTER UPDATE ON ppp_interface_aps
BEGIN
  UPDATE ap_map_revision SET revision=revision+1 WHERE singleton=1;
END;

CREATE TABLE ap_map_divergences (
  ap_id TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
  concentrator_id TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  from_interface TEXT NOT NULL,
  to_interface TEXT NOT NULL,
  revision INTEGER NOT NULL,
  matching INTEGER NOT NULL,
  total INTEGER NOT NULL,
  proof_at TEXT NOT NULL
);
