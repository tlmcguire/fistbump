CREATE TABLE submitted_packets (
  application_id INTEGER PRIMARY KEY REFERENCES applications(id) ON DELETE CASCADE,
  sha256 TEXT NOT NULL,
  zip BLOB NOT NULL
);
