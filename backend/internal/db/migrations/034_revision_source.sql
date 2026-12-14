-- Auto-tailor queue (item 16). Rounds carry their origin so the queue tray and the
-- diff review can tell them apart: 'manual' when the user started the round, 'auto'
-- when the scheduler queued it from a saved-search run. Existing rounds stay 'manual'.
ALTER TABLE revisions ADD COLUMN source TEXT NOT NULL DEFAULT 'manual';