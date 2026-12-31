-- Round 5: the documents the person writes are sealed with AES-256-GCM before they reach the
-- database, and an FTS index cannot hold ciphertext. The application search now matches
-- applications through their job's title and company (job_search); the notes themselves stay
-- sealed and are read on the job page. The job index keeps working: postings are not documents.
DROP TRIGGER IF EXISTS applications_fts_ai;
DROP TRIGGER IF EXISTS applications_fts_ad;
DROP TRIGGER IF EXISTS applications_fts_au;
DROP TABLE IF EXISTS application_search;