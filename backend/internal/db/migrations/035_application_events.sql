-- A timestamped story per application: created, stage moves, notes, resume attaches, PDF exports,
-- next steps, archive and restore. Append-only — a correction is a new event. Bulk changes share a
-- batch id so the timeline can group them into one line.
CREATE TABLE IF NOT EXISTS application_events (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    kind           TEXT NOT NULL,
    detail         TEXT NOT NULL DEFAULT '',
    batch_id       TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS application_events_app ON application_events (application_id, id);