CREATE TABLE consumed_alert_messages (
  digest TEXT PRIMARY KEY,
  scanned_at TEXT NOT NULL
);

CREATE TABLE job_alert_inbox (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  listing_url TEXT NOT NULL UNIQUE,
  received_at TEXT NOT NULL,
  dismissed_at TEXT
);
