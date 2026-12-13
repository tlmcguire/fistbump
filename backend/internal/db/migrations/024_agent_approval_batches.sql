CREATE TABLE agent_approval_batches (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  connection_id INTEGER NOT NULL REFERENCES agent_connections(id) ON DELETE CASCADE,
  request_key TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
  UNIQUE (connection_id, request_key)
);

ALTER TABLE agent_approvals ADD COLUMN batch_id INTEGER REFERENCES agent_approval_batches(id) ON DELETE CASCADE;
CREATE INDEX agent_approval_batch_items ON agent_approvals(batch_id, id) WHERE batch_id IS NOT NULL;
