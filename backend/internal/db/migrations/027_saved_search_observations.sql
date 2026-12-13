CREATE TABLE saved_search_observations (
  search_id INTEGER NOT NULL REFERENCES saved_search_schedules(search_id) ON DELETE CASCADE,
  identity TEXT NOT NULL,
  facts TEXT NOT NULL,
  observed_at TEXT NOT NULL,
  PRIMARY KEY (search_id, identity)
);
CREATE INDEX saved_search_observations_recent ON saved_search_observations(search_id, observed_at DESC, identity);
