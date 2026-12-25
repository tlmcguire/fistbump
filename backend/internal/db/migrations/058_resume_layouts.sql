-- Item 132: custom resume layout templates (built-ins come from pdf.Styles).
CREATE TABLE IF NOT EXISTS resume_layouts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    ats_safe INTEGER NOT NULL DEFAULT 1,
    sections TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
