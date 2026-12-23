-- Item 52: career tracks. A track is a named lineage of saved resumes (for example "Backend" versus
-- "Platform lead"); tailoring, the library and version history are scoped to the active track through the
-- resumes it owns. Everything that existed before belongs to the default track (id 1), so no row is lost.
-- resumes.track_id carries no REFERENCES clause: SQLite cannot add one with a non-null default, and the
-- API checks the track exists.
CREATE TABLE IF NOT EXISTS career_tracks (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ','now'))
);
INSERT OR IGNORE INTO career_tracks (id, name) VALUES (1, 'Main');
ALTER TABLE resumes ADD COLUMN track_id INTEGER NOT NULL DEFAULT 1;
CREATE INDEX IF NOT EXISTS resumes_track ON resumes (track_id);
