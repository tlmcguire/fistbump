CREATE TABLE installed_plugins (
  id TEXT PRIMARY KEY,
  origin TEXT NOT NULL CHECK (origin IN ('catalog', 'local')),
  manifest TEXT NOT NULL,
  enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1))
);
