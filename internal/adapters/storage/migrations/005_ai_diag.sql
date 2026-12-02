CREATE TABLE IF NOT EXISTS ai_pseudonym_seq (
  company_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  next_seq INTEGER NOT NULL,
  PRIMARY KEY (company_id, kind)
);

CREATE TABLE IF NOT EXISTS ai_pseudonyms (
  company_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  hmac_tag TEXT NOT NULL,
  alias TEXT NOT NULL,
  sealed_value BLOB NOT NULL,
  wrapped_key BLOB NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (company_id, kind, hmac_tag),
  UNIQUE (company_id, alias)
);

CREATE TABLE IF NOT EXISTS ai_query_audit (
  id TEXT PRIMARY KEY,
  query_id TEXT NOT NULL DEFAULT '',
  user_name TEXT NOT NULL,
  user_role TEXT NOT NULL,
  company_id TEXT NOT NULL,
  provider TEXT NOT NULL,
  model TEXT NOT NULL,
  tools_json TEXT NOT NULL,
  targets_json TEXT NOT NULL,
  scope_label TEXT NOT NULL DEFAULT '',
  question_masked TEXT NOT NULL DEFAULT '',
  duration_ms INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL,
  reason TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ai_query_audit_company_created
  ON ai_query_audit(company_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_ai_query_audit_query_id
  ON ai_query_audit(company_id, query_id, created_at ASC);

CREATE TABLE IF NOT EXISTS ai_live_rate_limit (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  company_id TEXT NOT NULL,
  device_id TEXT NOT NULL,
  created_at_ns INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ai_live_rate_limit_company_time
  ON ai_live_rate_limit(company_id, created_at_ns);

CREATE INDEX IF NOT EXISTS idx_ai_live_rate_limit_device_time
  ON ai_live_rate_limit(company_id, device_id, created_at_ns);
