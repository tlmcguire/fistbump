ALTER TABLE catalog_listings ADD COLUMN verification_status TEXT NOT NULL DEFAULT '' CHECK (verification_status IN ('', 'open', 'closed'));
ALTER TABLE catalog_listings ADD COLUMN checked_at TEXT NOT NULL DEFAULT '';
