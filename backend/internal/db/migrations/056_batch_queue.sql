-- Item 126: batch queue for fit-checks and drafts.
CREATE TABLE IF NOT EXISTS batch_queue (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('fit', 'draft')),
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'done')),
    decision TEXT NOT NULL DEFAULT '' CHECK (decision IN ('', 'accept', 'reject')),
    result TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS batch_queue_status ON batch_queue (status, id);
