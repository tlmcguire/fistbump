-- Which score produced each shortlist entry: "fit:82", "semantic:76" or "pay:150000", the
-- posting's value for the rule threshold it cleared with the smallest margin. Empty when the
-- rule had no numeric threshold. Added by columnMigrations, which runs the file only when the
-- column is missing.
ALTER TABLE search_shortlist ADD COLUMN matched_by TEXT NOT NULL DEFAULT '';