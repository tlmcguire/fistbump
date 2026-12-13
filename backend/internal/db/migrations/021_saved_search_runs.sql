ALTER TABLE saved_search_schedules ADD COLUMN running_at TEXT;

CREATE TABLE saved_search_runs (
  id INTEGER PRIMARY KEY,
  search_id INTEGER NOT NULL REFERENCES saved_searches(id) ON DELETE CASCADE,
  finished_at TEXT NOT NULL,
  error TEXT NOT NULL DEFAULT '',
  new_count INTEGER NOT NULL DEFAULT 0,
  changed_count INTEGER NOT NULL DEFAULT 0,
  partial INTEGER NOT NULL DEFAULT 0 CHECK (partial IN (0, 1))
);
CREATE INDEX saved_search_runs_lookup ON saved_search_runs(search_id, id DESC);
