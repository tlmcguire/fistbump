-- Item 111: references, who got which resume version, and contact notes.
CREATE TABLE IF NOT EXISTS "references" (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    contact        TEXT NOT NULL DEFAULT '',
    resume_versions TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(resume_versions)),
    notes          TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS references_app ON "references" (application_id);
