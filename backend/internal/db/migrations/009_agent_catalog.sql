CREATE TABLE agent_connections (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('search', 'automate')),
  token_hash TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL
);

CREATE TABLE catalog_listings (
  id INTEGER PRIMARY KEY,
  listing_url TEXT NOT NULL UNIQUE,
  company_name TEXT NOT NULL,
  position_title TEXT NOT NULL,
  location TEXT NOT NULL,
  work_mode TEXT NOT NULL,
  raw_text TEXT NOT NULL,
  close_date TEXT,
  imported_at TEXT NOT NULL
);
