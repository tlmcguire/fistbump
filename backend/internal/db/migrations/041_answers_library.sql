-- Item 54: a durable library of answers to common application questions (why this company, visa status,
-- availability). Editing an answer adds a version; nothing is overwritten. Tags are a JSON array of strings.
CREATE TABLE IF NOT EXISTS answers (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  question   TEXT NOT NULL,
  tags       TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS answer_versions (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  answer_id  INTEGER NOT NULL REFERENCES answers(id) ON DELETE CASCADE,
  version    INTEGER NOT NULL,
  body       TEXT NOT NULL,
  created_at TEXT NOT NULL,
  UNIQUE (answer_id, version)
);
