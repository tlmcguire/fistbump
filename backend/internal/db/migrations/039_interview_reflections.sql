-- Item 49: a short note after each interview, tied to one application and one calendar interview.
-- event_id points at events(id) without a foreign key on purpose: calendar plans are not part of the
-- JSON export, so a restored reflection must not depend on them; the event's title and start are
-- copied here so the note still reads correctly if the plan is later removed.
CREATE TABLE IF NOT EXISTS interview_reflections (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    event_id       INTEGER NOT NULL,
    event_title    TEXT NOT NULL DEFAULT '',
    event_at       TEXT NOT NULL DEFAULT '',
    rating         INTEGER NOT NULL DEFAULT 0,
    asked          TEXT NOT NULL DEFAULT '',
    how_it_went    TEXT NOT NULL DEFAULT '',
    study          TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS interview_reflections_event ON interview_reflections (event_id);
CREATE INDEX IF NOT EXISTS interview_reflections_app ON interview_reflections (application_id, event_at);
