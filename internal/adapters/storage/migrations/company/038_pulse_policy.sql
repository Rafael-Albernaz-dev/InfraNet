CREATE TABLE pulse_policies (
 device_id TEXT UNIQUE REFERENCES devices(id) ON DELETE CASCADE,
 group_id TEXT UNIQUE REFERENCES device_groups(id) ON DELETE CASCADE,
 company_policy INTEGER UNIQUE CHECK(company_policy=1),
 altered_at TEXT NOT NULL,
 altered_by TEXT NOT NULL,
 revision INTEGER NOT NULL CHECK(revision > 0),
 ping_seconds INTEGER NOT NULL,
 losses_to_offline INTEGER NOT NULL,
 read_seconds INTEGER NOT NULL,
 CHECK((device_id IS NOT NULL) + (group_id IS NOT NULL) + (company_policy IS NOT NULL) = 1)
);
