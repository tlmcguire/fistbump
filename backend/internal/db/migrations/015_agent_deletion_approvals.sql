ALTER TABLE agent_approvals RENAME TO agent_approvals_previous;

CREATE TABLE agent_approvals (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  connection_id INTEGER NOT NULL REFERENCES agent_connections(id) ON DELETE CASCADE,
  action TEXT NOT NULL CHECK (action IN ('import', 'import_and_save', 'save', 'share_listing', 'watch_board', 'share_board', 'delete_records')),
  payload TEXT NOT NULL,
  decision TEXT NOT NULL DEFAULT 'pending' CHECK (decision IN ('pending', 'approved', 'declined')),
  catalog_id INTEGER NOT NULL DEFAULT 0,
  job_id INTEGER NOT NULL DEFAULT 0,
  relay_status TEXT NOT NULL DEFAULT '' CHECK (relay_status IN ('', 'queued', 'known')),
  relay_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  expires_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '+1 day'))
);

INSERT INTO agent_approvals
  (id, connection_id, action, payload, decision, catalog_id, job_id, relay_status, relay_id, created_at, expires_at)
SELECT id, connection_id, action, payload, decision, catalog_id, job_id, relay_status, relay_id, created_at, expires_at
FROM agent_approvals_previous;

INSERT INTO sqlite_sequence (name, seq)
SELECT 'agent_approvals', seq FROM sqlite_sequence WHERE name = 'agent_approvals_previous'
AND NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'agent_approvals');
UPDATE sqlite_sequence SET seq = MAX(seq, COALESCE(
  (SELECT seq FROM sqlite_sequence WHERE name = 'agent_approvals_previous'), 0))
WHERE name = 'agent_approvals';

DROP TABLE agent_approvals_previous;

CREATE INDEX agent_approvals_connection ON agent_approvals(connection_id, expires_at);
CREATE INDEX agent_approvals_pending ON agent_approvals(decision, expires_at);
