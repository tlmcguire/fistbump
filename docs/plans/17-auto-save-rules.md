# 17. Auto-save rules

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Planned
**Depends on:** [14](14-saved-search-auto-refresh.md) — scheduler hook on `saved-search-run`.

## Goal
"Anything matching *remote Python* with fit ≥ 70% saves itself." Rules turn recurring searches into a silent intake so good jobs are never missed between manual sessions — while the user still decides whether to tailor or track them.

## Current state (verified 2026-12-13)
- Saved searches exist with `query_json` and `seen_keys_json`; search results carry a deterministic `fit` percent (`backend/internal/connectors` `Fit`).
- Jobs can be created from postings (`POST /v1/jobs`, Greenhouse import route). No automatic intake exists.

## Scope
In:
- A `saved_search_rules` concept: each saved search can carry `{auto_save: bool, min_fit: int, max_missing: int}`.
- Scheduler hook: when a run finds new postings, those passing the rule are saved as jobs (source `auto`) and flagged for review.
- Renderer: rule controls on the saved-search row; a "Saved automatically" badge on auto-intaked jobs.
Out:
- Auto-tailoring from rules (that is item 16; rules and queue compose but stay separate settings).
- Notifications from auto-saves (item 15 covers new-match alerts generally).

## Design
- Extend `saved_searches.query_json` handling with a sibling `rules_json` column rather than overloading the query: `{auto_save, min_fit, max_missing}`.
- The intake path reuses the existing import/refresh logic (dedupe by source/board/external_id is already enforced), marking `jobs` rows created by rules with a `saved_by_rule` flag or a `source` variant so the UI can badge and filter them.
- Every auto-save is logged in the run row (item 14's `saved_search_runs` gains `saved_count`) so history shows what was intakeed.

## Phases & tasks

### Phase 1 — Backend
- [ ] `rules_json` column on `saved_searches` (migration) + store functions.
- [ ] Scheduler hook: after a run, save qualifying new postings; dedupe against existing jobs.
- [ ] `saved_search_runs.saved_count`.

### Phase 2 — Renderer
- [ ] Rule editor on each saved search (checkbox + fit slider + max-missing stepper).
- [ ] "Saved automatically" badge on auto-intaked jobs; filter chip to show only them.

### Phase 3 — Tests and docs
- [ ] Unit: rule gating on fit/max-missing; dedupe prevents double-save.
- [ ] E2E: fake searcher finds 2 new postings, 1 above threshold → exactly 1 saved job, badged.
- [ ] Update api.md, schema.md.

## API / schema changes
- `saved_searches.rules_json` column (migration).
- `saved_search_runs.saved_count` column (with item 14).
- No new settings keys beyond item 14's.

## Acceptance criteria
- [ ] A saved search with a rule saves only new postings meeting fit and max-missing.
- [ ] Auto-saved jobs are badged and never duplicated across runs.
- [ ] Turning the rule off stops intake immediately; existing jobs are untouched.
- [ ] `go test ./...` and e2e pass.

## Risks & notes
- Keep intake quiet: no dialogs, no focus stealing; the badge and the Jobs tab are enough.
- Cap saves per run (e.g. 20) so a bad rule cannot flood the database.