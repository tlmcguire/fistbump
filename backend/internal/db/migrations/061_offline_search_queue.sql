-- Round 5: the offline search queue. When a saved-search run finds the app offline, the search
-- is queued (offline_queued_at set) and its next check moves up to a short retry, so it runs as
-- soon as connectivity returns instead of waiting for the full interval. The next successful run
-- clears the badge. NULL means not waiting.
ALTER TABLE saved_search_schedules ADD COLUMN offline_queued_at TEXT;