-- Item 69: the "What left my machine" audit log. One row per outbound HTTP request the app made:
-- where it went, why, and how many bytes went each way. Query strings, bodies, headers, keys and
-- tokens are never stored; path holds a coarse class of the path (see internal/outbound).
-- The table is bounded by the writer, which keeps the newest rows only.
-- IF NOT EXISTS because the file also runs on every open (db.cacheMigrations), so the table exists
-- even when a database's user_version was moved past 043 by a build that merged other migrations first.
CREATE TABLE IF NOT EXISTS outbound_log (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  at         TEXT NOT NULL,
  host       TEXT NOT NULL,
  path       TEXT NOT NULL DEFAULT '',
  purpose    TEXT NOT NULL DEFAULT '',
  method     TEXT NOT NULL DEFAULT '',
  status     INTEGER NOT NULL DEFAULT 0,
  sent       INTEGER NOT NULL DEFAULT 0,
  received   INTEGER NOT NULL DEFAULT 0,
  failed     INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS outbound_log_host ON outbound_log(host);
