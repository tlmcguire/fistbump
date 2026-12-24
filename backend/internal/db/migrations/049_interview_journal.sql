-- Item 129: an outcome journal per interview event, distinct from reflections (49).
-- event_id points at events(id) without a foreign key, as in 039, so a restored entry
-- still reads correctly if the calendar plan is later removed; title and start are copied in.
CREATE TABLE IF NOT EXISTS interview_journal (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    event_id       INTEGER NOT NULL,
    event_title    TEXT NOT NULL DEFAULT '',
    event_at       TEXT NOT NULL DEFAULT '',
    outcome        TEXT NOT NULL,
    feedback       TEXT NOT NULL DEFAULT '',
    lessons        TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS interview_journal_app ON interview_journal (application_id, event_at);
CREATE INDEX IF NOT EXISTS interview_journal_event ON interview_journal (event_id);
