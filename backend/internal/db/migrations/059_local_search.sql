-- Round 5: instant search over the person's own data. The catalog has its own FTS5 index
-- (031_listing_index.sql) for discovery recall; these two cover what this computer holds —
-- saved jobs and application history — so "find that posting I saved last month" is instant
-- and works offline. Both indexes are kept in sync by triggers on their source tables, and
-- backfilled here for whatever the app already holds.
--
-- job_search and application_search are both external-content indexes (content= their source
-- table, rowid = the source row id), the pattern SQLite documents for trigger-synced FTS5: a
-- plain FTS5 table rejects the 'delete' command its triggers need. application_search indexes
-- the notes only; application results join back to their job for the title and company, so a
-- job's fields are never stale in here.
CREATE VIRTUAL TABLE IF NOT EXISTS job_search USING fts5(
  position_title,
  company_name,
  description,
  content='jobs',
  content_rowid='id',
  tokenize = 'porter unicode61'
);

CREATE VIRTUAL TABLE IF NOT EXISTS application_search USING fts5(
  notes,
  content='applications',
  content_rowid='id',
  tokenize = 'porter unicode61'
);

CREATE TRIGGER IF NOT EXISTS jobs_fts_ai AFTER INSERT ON jobs BEGIN
  INSERT INTO job_search(rowid, position_title, company_name, description)
  VALUES (new.id, new.position_title, new.company_name, new.description);
END;

CREATE TRIGGER IF NOT EXISTS jobs_fts_ad AFTER DELETE ON jobs BEGIN
  INSERT INTO job_search(job_search, rowid, position_title, company_name, description)
  VALUES ('delete', old.id, old.position_title, old.company_name, old.description);
END;

CREATE TRIGGER IF NOT EXISTS jobs_fts_au AFTER UPDATE OF position_title, company_name, description ON jobs BEGIN
  INSERT INTO job_search(job_search, rowid, position_title, company_name, description)
  VALUES ('delete', old.id, old.position_title, old.company_name, old.description);
  INSERT INTO job_search(rowid, position_title, company_name, description)
  VALUES (new.id, new.position_title, new.company_name, new.description);
END;

CREATE TRIGGER IF NOT EXISTS applications_fts_ai AFTER INSERT ON applications BEGIN
  INSERT INTO application_search(rowid, notes) VALUES (new.id, new.notes);
END;

CREATE TRIGGER IF NOT EXISTS applications_fts_ad AFTER DELETE ON applications BEGIN
  INSERT INTO application_search(application_search, rowid, notes) VALUES ('delete', old.id, old.notes);
END;

CREATE TRIGGER IF NOT EXISTS applications_fts_au AFTER UPDATE OF notes ON applications BEGIN
  INSERT INTO application_search(application_search, rowid, notes) VALUES ('delete', old.id, old.notes);
  INSERT INTO application_search(rowid, notes) VALUES (new.id, new.notes);
END;

INSERT INTO job_search(rowid, position_title, company_name, description)
  SELECT id, position_title, company_name, description FROM jobs;

INSERT INTO application_search(rowid, notes)
  SELECT id, notes FROM applications;