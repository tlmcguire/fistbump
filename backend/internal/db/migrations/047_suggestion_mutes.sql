-- Item 42: muted adjacent-demand pairings and "not now" suppressions.
CREATE TABLE IF NOT EXISTS suggestion_mutes (
  id INTEGER PRIMARY KEY,
  soc TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('mute', 'not_now')),
  muted_until TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS suggestion_mutes_soc ON suggestion_mutes(soc, kind);
