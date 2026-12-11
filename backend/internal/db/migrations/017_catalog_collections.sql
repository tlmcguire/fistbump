CREATE TABLE catalog_collections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  provider TEXT NOT NULL CHECK (provider IN ('web', 'linkedin', 'indeed', 'handshake')),
  search_query TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE catalog_collection_listings (
  collection_id INTEGER NOT NULL REFERENCES catalog_collections(id) ON DELETE CASCADE,
  listing_id INTEGER NOT NULL REFERENCES catalog_listings(id) ON DELETE CASCADE,
  PRIMARY KEY (collection_id, listing_id)
);

CREATE INDEX catalog_collection_listing ON catalog_collection_listings(listing_id);
