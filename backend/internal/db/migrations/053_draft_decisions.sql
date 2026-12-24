-- Item 107: accept/reject/edit decisions on drafts, used to bias future draft generation.
CREATE TABLE IF NOT EXISTS draft_decisions (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    draft_id   INTEGER NOT NULL REFERENCES application_drafts(id) ON DELETE CASCADE,
    job_id     INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    decision   TEXT NOT NULL,
    edited_text TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS draft_decisions_kind ON draft_decisions (job_id, kind);
