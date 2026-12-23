-- Item 68: posting lifecycle signals. One row per posting key (the item 24 key:
-- source/board/external_id, or the canonical identity) with what every search that
-- returned it has observed: when it was first and last seen, a hash of its parsed
-- requirements, and when it changed, vanished or came back. Nothing here is fetched:
-- rows are written from results the searches already return.
CREATE TABLE posting_lifecycle (
  posting_key             TEXT PRIMARY KEY,
  -- lower(company|title|location); spots the same role reposted under a new ID.
  role_key                TEXT NOT NULL DEFAULT '',
  first_seen_at           TEXT NOT NULL,
  last_seen_at            TEXT NOT NULL,
  -- sha256 of the parsed requirements and skills; '' when the text was not available.
  content_hash            TEXT NOT NULL DEFAULT '',
  requirements_changed_at TEXT,
  reposted_at             TEXT,
  repost_count            INTEGER NOT NULL DEFAULT 0,
  -- set when a complete check of a search that had it no longer returns it; cleared
  -- when any search sees it again.
  vanished_at             TEXT
);

CREATE INDEX posting_lifecycle_role ON posting_lifecycle(role_key) WHERE role_key <> '';

-- Saved searches have been recording sightings since item 24; start from those so a
-- posting that has been around for months does not look new.
INSERT INTO posting_lifecycle (posting_key, first_seen_at, last_seen_at)
  SELECT posting_key, MIN(first_seen_at), MAX(last_seen_at) FROM search_seen GROUP BY posting_key;
