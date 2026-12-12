CREATE TABLE saved_search_schedules (
  search_id INTEGER PRIMARY KEY REFERENCES saved_searches(id) ON DELETE CASCADE,
  interval_hours INTEGER NOT NULL CHECK (interval_hours IN (6, 12, 24, 168)),
  next_run_at TEXT NOT NULL,
  last_run_at TEXT,
  last_error TEXT NOT NULL DEFAULT '',
  latest_result TEXT NOT NULL DEFAULT 'null'
);
