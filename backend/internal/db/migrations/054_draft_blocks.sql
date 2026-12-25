-- Item 119: structured cover-letter blocks.
CREATE TABLE IF NOT EXISTS draft_blocks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    draft_id INTEGER NOT NULL REFERENCES application_drafts(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('greeting', 'pitch', 'evidence', 'close')),
    text TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS draft_blocks_draft ON draft_blocks (draft_id, position, id);
