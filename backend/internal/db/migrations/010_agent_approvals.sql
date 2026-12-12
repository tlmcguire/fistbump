ALTER TABLE agent_connections RENAME TO agent_connections_previous;

CREATE TABLE agent_connections (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('search', 'review', 'automate')),
  token_hash TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL
);

INSERT INTO agent_connections (id, name, mode, token_hash, created_at)
SELECT id, name, mode, token_hash, created_at FROM agent_connections_previous;

DROP TABLE agent_connections_previous;

CREATE TABLE agent_approvals (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  connection_id INTEGER NOT NULL REFERENCES agent_connections(id) ON DELETE CASCADE,
  action TEXT NOT NULL CHECK (action IN ('import', 'import_and_save', 'save')),
  payload TEXT NOT NULL,
  decision TEXT NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending', 'approved', 'declined')),
  catalog_id INTEGER NOT NULL DEFAULT 0,
  job_id INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  expires_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '+1 day'))
);

CREATE INDEX agent_approvals_connection ON agent_approvals(connection_id, expires_at);
CREATE INDEX agent_approvals_pending ON agent_approvals(decision, expires_at);
