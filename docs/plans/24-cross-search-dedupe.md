# 24. Cross-search dedupe awareness

**Wave:** 2 · **Phase:** G — Job Discovery & Insight · **Effort:** S · **Status:** Planned
**Depends on:** [14](14-saved-search-auto-refresh.md) — run history makes "seen before" richer, but the base feature works without it.

## Goal
When a posting shows up in more than one search (or reappears after weeks), the user sees it: "seen in 2 other searches" or "first spotted 3 weeks ago". No more re-discovering the same role or wondering whether a job is new.

## Current state (verified 2026-12-13)
- Within one search, duplicate postings of the same title at one company are folded (`Posting.Duplicates`, "Also in N other locations").
- Saved searches track `seen_keys_json` per search, but nothing correlates a posting across searches.
- Jobs are deduped on save by source/board/external_id.

## Scope
In:
- A `search_seen` mapping: `(search_id, posting_key, first_seen_at, last_seen_at)` written on every run (manual or auto).
- Search results and saved jobs show "seen in N searches" / "first seen <date>" when the posting key was seen elsewhere.
- A "new only" toggle that hides postings seen in any earlier run of the current search.
Out:
- Global dedupe across different ATS boards for the same real job (hard, ambiguous — skip).
- Changing existing within-search fold behavior.

## Design
- Posting key = `source:board:external_id` (the same key saved searches already use in `seen_keys_json`).
- On each run, upsert `search_seen` rows; the UI query asks "which keys have I seen besides this search" in one grouped query.
- Keep it read-mostly: the table grows with runs; garbage-collect rows for deleted saved searches (extends the existing gc in `backend/internal/store/gc.go`).

## Phases & tasks

### Phase 1 — Backend
- [ ] `search_seen` table + migration; upsert on run (manual and scheduled).
- [ ] Endpoint or response enrichment: `seen_in_searches`, `first_seen_at` on results and saved jobs.
- [ ] GC for deleted searches.

### Phase 2 — Renderer
- [ ] "Seen in N searches" chip on result cards and saved jobs; tooltip names the searches.
- [ ] "New only" toggle in the search toolbar.

### Phase 3 — Docs & tests
- [ ] api.md, schema.md; unit tests for upsert/dedupe; e2e for the chip.

## API / schema changes
- New table `search_seen` (migration; schema.md).
- Response enrichment fields on search results.

## Acceptance criteria
- [ ] A posting found by two searches shows "seen in 2 searches" in both.
- [ ] "New only" hides every posting seen in any earlier run of that search.
- [ ] Deleting a saved search removes its rows (gc).
- [ ] No measurable slowdown on searches with 10k+ seen rows (indexed query).
- [ ] `go test ./...` passes.

## Risks & notes
- Keep writes cheap (single batched upsert per run); this table must never slow a search down.