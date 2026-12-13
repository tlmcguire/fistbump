CREATE TABLE agent_activity (
  id INTEGER PRIMARY KEY,
  connection_id INTEGER NOT NULL,
  connection_name TEXT NOT NULL,
  action TEXT NOT NULL,
  outcome TEXT NOT NULL,
  target_id INTEGER,
  occurred_at TEXT NOT NULL
);
