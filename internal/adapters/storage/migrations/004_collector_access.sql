ALTER TABLE grants ADD COLUMN user_id TEXT NOT NULL DEFAULT '';
ALTER TABLE grants ADD COLUMN machine_id TEXT NOT NULL DEFAULT '';

CREATE TABLE collector_access (
 id INTEGER PRIMARY KEY CHECK(id=1),
 state_json TEXT NOT NULL CHECK(json_valid(state_json))
);
