-- FTS5 index over recently imported catalog listings. Derived data for the opt-in semantic
-- search boost: it widens a discovery search with listings this computer already knows, so
-- it is rebuilt from catalog_listings whenever the boost runs and the catalog changed.
-- listing_id and imported_at are UNINDEXED attributes carried for joining and pruning.
CREATE VIRTUAL TABLE IF NOT EXISTS listing_index USING fts5(
  title,
  company,
  location,
  listing_url,
  work_mode UNINDEXED,
  listing_id UNINDEXED,
  imported_at UNINDEXED,
  tokenize = 'porter unicode61'
);

-- One row tracking the catalog state at the last index sync, so a search only pays for a
-- rebuild when the catalog actually changed.
CREATE TABLE IF NOT EXISTS listing_index_sync (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  row_count INTEGER NOT NULL,
  max_id INTEGER NOT NULL,
  synced_at TEXT NOT NULL
);