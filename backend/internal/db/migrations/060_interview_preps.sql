-- Round 5: the interview-stage auto-prep pack. Built deterministically when an application
-- moves to Interviewing (and lazily on first read if the hook missed it); the questions come
-- from the posting's own requirements and skills, never a model. The content is a snapshot:
-- it records what was known when the pack was built.
CREATE TABLE IF NOT EXISTS interview_preps (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  application_id INTEGER NOT NULL UNIQUE REFERENCES applications(id) ON DELETE CASCADE,
  job_id         INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  generated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now')),
  content        TEXT NOT NULL CHECK (json_valid(content))
);