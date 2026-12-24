-- Item 108: canned stage sequences per job type for the tracker. Stages are stored as a
-- JSON array of pipeline stage names; an application created from a template records the
-- template it came from, and defaults to its first stage. No template means the fixed
-- default sequence is unchanged.
CREATE TABLE IF NOT EXISTS pipeline_templates (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL,
    job_type   TEXT NOT NULL DEFAULT '',
    stages     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(stages)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
ALTER TABLE applications ADD COLUMN pipeline_template_id INTEGER REFERENCES pipeline_templates(id) ON DELETE SET NULL;
