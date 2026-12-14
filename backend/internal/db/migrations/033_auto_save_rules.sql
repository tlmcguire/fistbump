-- Auto-save rules (item 17). Each saved search can carry a rule — {auto_save, min_fit,
-- max_missing} — so a scheduled check intake new postings that clear the fit threshold
-- as jobs, badged for review. Runs record how many postings a rule intake; jobs the
-- rule created carry the flag so the UI can badge and filter them.
ALTER TABLE saved_searches ADD COLUMN rules_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE saved_search_runs ADD COLUMN saved_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN saved_by_rule INTEGER NOT NULL DEFAULT 0;