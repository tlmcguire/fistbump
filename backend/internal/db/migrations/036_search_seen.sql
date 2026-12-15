-- Item 24: cross-search dedupe awareness. One row per (saved search, posting key) a check
-- has seen, with when the search first and last saw it. Written on every scheduled or manual
-- run; the search views use it to say "seen in N other searches" and to hide postings a
-- search already showed. Deleting a saved search cascades its rows away.
CREATE TABLE search_seen (
  search_id      INTEGER NOT NULL REFERENCES saved_searches(id) ON DELETE CASCADE,
  posting_key    TEXT NOT NULL,
  first_seen_at  TEXT NOT NULL,
  last_seen_at   TEXT NOT NULL,
  PRIMARY KEY (search_id, posting_key)
);

-- The cross-search question ("which keys have I seen besides this search") is answered by
-- posting_key alone, so it gets its own index.
CREATE INDEX search_seen_posting_key ON search_seen(posting_key);