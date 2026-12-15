-- Personal intelligence: what Fistbump has learned about the person's taste and skills.
-- Every row keeps its content in `sealed`, an AES-256-GCM value written by the secure package.
-- Only ids, kinds and timestamps stay readable, and the `dedupe` / `key_hash` columns hold keyed
-- hashes, never the words they stand for.

-- One row per thing the person did or said about a job: derived from what they save, apply to,
-- or throw away, or given by hand as a like or dislike. A derived signal is written once (dedupe).
CREATE TABLE IF NOT EXISTS intel_signals (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  kind       TEXT NOT NULL CHECK (kind IN ('saved','applied','interviewing','offered','rejected','trashed','like','dislike')),
  dedupe     TEXT UNIQUE,
  created_at TEXT NOT NULL,
  sealed     BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS intel_signals_created ON intel_signals(created_at);

-- Skills the person is working on or wants, beyond what the resume already lists.
CREATE TABLE IF NOT EXISTS intel_skills (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  key_hash   TEXT NOT NULL UNIQUE,
  status     TEXT NOT NULL CHECK (status IN ('learning','want','practiced')),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  sealed     BLOB NOT NULL
);

-- Things the person said outright that they like or dislike: a skill, company, work mode, place or word.
CREATE TABLE IF NOT EXISTS intel_preferences (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  key_hash   TEXT NOT NULL UNIQUE,
  trait_kind TEXT NOT NULL CHECK (trait_kind IN ('skill','company','mode','place','word')),
  polarity   INTEGER NOT NULL CHECK (polarity IN (-1, 1)),
  created_at TEXT NOT NULL,
  sealed     BLOB NOT NULL
);

-- A sealed sentinel that says whether the data key still opens this database.
CREATE TABLE IF NOT EXISTS intel_meta (
  key    TEXT PRIMARY KEY,
  sealed BLOB NOT NULL
);
