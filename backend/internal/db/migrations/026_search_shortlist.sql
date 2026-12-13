ALTER TABLE saved_search_schedules ADD COLUMN shortlist_rule TEXT NOT NULL DEFAULT 'null';
ALTER TABLE saved_search_runs ADD COLUMN shortlisted_count INTEGER NOT NULL DEFAULT 0;

CREATE TABLE search_shortlist (
  search_id INTEGER NOT NULL REFERENCES saved_searches(id) ON DELETE CASCADE,
  identity TEXT NOT NULL,
  posting_json TEXT NOT NULL,
  added_at TEXT NOT NULL,
  dismissed INTEGER NOT NULL DEFAULT 0 CHECK (dismissed IN (0, 1)),
  PRIMARY KEY (search_id, identity)
);
CREATE INDEX search_shortlist_recent ON search_shortlist(search_id, dismissed, added_at DESC);
