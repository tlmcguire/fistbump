-- Item 96: the master bullet bank. Strong resume bullets saved once and reused when tailoring. skills is a JSON
-- array of normalised skill names; source records where the bullet came from (typed in, taken from the master
-- resume, or from an accepted suggestion). experience_id is the role it came from, kept only while that role
-- exists. uses counts how many times the bullet was inserted into a tailoring round. The text is unique
-- ignoring case, so saving the same bullet twice is a conflict, not a copy.
CREATE TABLE IF NOT EXISTS bullet_bank (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  text          TEXT NOT NULL,
  skills        TEXT NOT NULL DEFAULT '[]',
  source        TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','resume','accepted_suggestion')),
  experience_id INTEGER REFERENCES experiences(id) ON DELETE SET NULL,
  uses          INTEGER NOT NULL DEFAULT 0,
  created_at    TEXT NOT NULL,
  updated_at    TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS bullet_bank_text ON bullet_bank(text COLLATE NOCASE);
CREATE INDEX IF NOT EXISTS bullet_bank_experience ON bullet_bank(experience_id);
