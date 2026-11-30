CREATE TABLE collector_samples (
 kind TEXT NOT NULL CHECK(kind IN ('ping','metric')),
 device_id TEXT NOT NULL,
 at_bucket INTEGER NOT NULL,
 success INTEGER NOT NULL CHECK(success IN (0,1)),
 PRIMARY KEY(kind,device_id,at_bucket)
) WITHOUT ROWID;
CREATE INDEX collector_samples_retention ON collector_samples(at_bucket);
