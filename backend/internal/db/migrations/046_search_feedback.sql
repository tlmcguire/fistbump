-- Item 45: explicit relevance feedback on search results. One row per listing the person voted
-- on: polarity is 1 (more like this) or -1 (fewer), and posting_key is the listing's stable
-- identity, so the same listing keeps its vote across searches and launches. Votes nudge the
-- order of the next relevance search; they never hide a listing, and clearing a vote deletes
-- the row so the listing ranks as if never voted on. Everything stays on this computer.
CREATE TABLE IF NOT EXISTS search_feedback (
  posting_key TEXT PRIMARY KEY,
  polarity    INTEGER NOT NULL CHECK (polarity IN (-1, 1)),
  updated_at  TEXT NOT NULL
);