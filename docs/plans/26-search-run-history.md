# 26. Saved-search run history & trends

**Wave:** 2 · **Phase:** G — Job Discovery & Insight · **Effort:** S · **Status:** Planned
**Depends on:** nothing new — the `saved_search_runs` table and the history endpoint are already in the app; this builds the UI over them.

## Goal
See what each saved search has been doing over time: runs, how many roles found, how many new. "This search surfaced 40 roles this month, 12 new" turns a pinned search into a small instrument instead of a button.

## Current state (verified v0.9.2)
- `saved_search_runs` is in the app: scheduled runs record `new_count`, `changed_count`, `partial`, `shortlisted_count` and errors (`backend/internal/store/saved_search_schedule.go`).
- `GET /v1/saved-searches/{id}/schedule/history` returns recent runs, and the schedule card shows the latest result ("N new / M updated", `app/renderer/views/job-parser/search-checks.js`).
- No history view or trend line exists in the renderer yet.

## Scope
In:
- History endpoint: shipped (`GET /v1/saved-searches/{id}/schedule/history`); no new backend work unless the renderer needs a wider date window.
- A history strip on each saved search: sparkline or count chips per day/week, last-run status (complete/partial/failed with error text).
- A "trends" line on Home or the Jobs tab: total new roles found across all searches this week.
Out:
- Alerts or notifications from trends (item 15 owns alerts).
- Export of history (item 38's JSON export can include it later).

## Design
- Read-only feature over the shipped runs table and history endpoint; no new writes.
- History endpoint paginates by date; renderer aggregates to days client-side (runs are few).
- Failed runs show their error inline — rate-limit history is useful context, not noise to hide.

## Phases & tasks

### Phase 1 — Backend
- [x] History route with limit — shipped (`GET /v1/saved-searches/{id}/schedule/history`); extend only if the renderer needs a date window.

### Phase 2 — Renderer
- [ ] History strip on saved-search rows; error text for partial/failed runs.
- [ ] Weekly totals line on Home ("18 new roles across 3 searches this week").

### Phase 3 — Docs
- [ ] api.md route; user guide.

## API / schema changes
- No new routes: `GET /v1/saved-searches/{id}/schedule/history` is shipped. No schema change (reads the existing `saved_search_runs` table).

## Acceptance criteria
- [ ] History lists runs with counts and status; failed runs name their error.
- [ ] Weekly totals on Home match the stored run rows exactly.
- [ ] Deleting a saved search removes its history from the UI.
- [ ] `go test ./...` passes.

## Risks & notes
- Keep the endpoint cheap: runs table is small and indexed by (saved_search_id, started_at).