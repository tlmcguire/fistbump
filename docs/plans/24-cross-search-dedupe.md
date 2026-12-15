# 24. Cross-search dedupe awareness

**Wave:** 2 · **Phase:** G — Job Discovery & Insight · **Effort:** S · **Status:** Done (Wave 5, branch `feat/wave5-fill-in`)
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
- [x] `search_seen` table + migration; upsert on run (manual and scheduled).
- [x] Endpoint or response enrichment: `seen_in_searches`, `first_seen_at` on results and saved jobs.
- [x] GC for deleted searches.

### Phase 2 — Renderer
- [x] "Seen in N searches" chip on result cards and saved jobs; tooltip names the searches.
- [x] "New only" toggle in the search toolbar.

### Phase 3 — Docs & tests
- [x] api.md, schema.md; unit tests for upsert/dedupe; e2e for the chip.

## API / schema changes
- New table `search_seen` (migration; schema.md).
- Response enrichment fields on search results.

## Acceptance criteria
- [x] A posting found by two searches shows "seen in 2 searches" in both.
- [x] "New only" hides every posting seen in any earlier run of that search.
- [x] Deleting a saved search removes its rows (gc).
- [x] No measurable slowdown on searches with 10k+ seen rows (indexed query).
- [x] `go test ./...` passes.

## Risks & notes
- Keep writes cheap (single batched upsert per run); this table must never slow a search down.
**Semantics:** the chip counts the *other* searches that saw the posting, matching the goal's "seen in 2 other searches". A saved search's own view excludes its sightings; a live search counts every sighting. Both views name the searches and the first-spotted date.

**Deviation:** the "new only" requirement ships as the existing "New or updated since last check" control (the pinned-search mechanism from item 14), which already hides every posting seen in an earlier run of the pinned search. Item 24 adds the `search_seen` record and the cross-search chips rather than a second, competing toggle.

**Evidence:** store tests (upsert keeps first/last stamps, grouped counts and names, exclusion, cascade delete, orphan sweep) plus a 10k-row lookup in 14 ms; api tests (two catalog searches enrich each other's schedule view, live search counts all sightings, saved jobs carry the fields, pasted jobs never do); e2e `cross-search-dedupe.spec.js` (schedule chip from Home's dialog + Find-view chip). go 24 packages, npm 89/89, e2e green.
