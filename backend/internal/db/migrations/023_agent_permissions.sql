ALTER TABLE agent_connections ADD COLUMN scopes TEXT NOT NULL DEFAULT '[]'
  CHECK (json_valid(scopes) AND json_type(scopes) = 'array');
ALTER TABLE agent_connections ADD COLUMN last_used_at TEXT;
