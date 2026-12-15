-- Intel, part two: traits the person muted, and the log of work wins that feeds the living resume and
-- the review packet. Content stays sealed; only ids, dates and the bullet's state are readable.

-- A learned trait the person told Intel to ignore. key_hash is the keyed hash of kind + label.
CREATE TABLE IF NOT EXISTS intel_mutes (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  key_hash   TEXT NOT NULL UNIQUE,
  created_at TEXT NOT NULL,
  sealed     BLOB NOT NULL
);

-- One thing the person got done at work. state tracks the resume bullet made from it:
-- new (not yet looked at), used (added to the resume) or dismissed.
CREATE TABLE IF NOT EXISTS intel_wins (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  occurred_on TEXT NOT NULL,
  state       TEXT NOT NULL DEFAULT 'new' CHECK (state IN ('new','used','dismissed')),
  created_at  TEXT NOT NULL,
  sealed      BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS intel_wins_day ON intel_wins(occurred_on);
