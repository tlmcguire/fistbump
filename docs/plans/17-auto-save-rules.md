# 17. Auto-save rules

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Done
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
- [x] `rules_json` column on `saved_searches` (migration) + store functions.
- [x] Scheduler hook: after a run, save qualifying new postings; dedupe against existing jobs.
- [x] `saved_search_runs.saved_count`.

### Phase 2 — Renderer
- [x] Rule editor on each saved search (checkbox + fit slider + max-missing stepper).
- [x] "Saved automatically" badge on auto-intaked jobs; filter chip to show only them.

### Phase 3 — Tests and docs
- [x] Unit: rule gating on fit/max-missing; dedupe prevents double-save.
- [x] E2E: fake searcher finds 2 new postings, 1 above threshold → exactly 1 saved job, badged.
- [x] Update api.md, schema.md.

## API / schema changes
- `saved_searches.rules_json` column (migration).
- `saved_search_runs.saved_count` column (with item 14).
- No new settings keys beyond item 14's.

## Acceptance criteria
- [x] A saved search with a rule saves only new postings meeting fit and max-missing.
- [x] Auto-saved jobs are badged and never duplicated across runs.
- [x] Turning the rule off stops intake immediately; existing jobs are untouched.
- [x] `go test ./...` and e2e pass.

## Build notes (Wave 1)
- Migration `033_auto_save_rules.sql` adds `saved_searches.rules_json`, `saved_search_runs.saved_count` and `jobs.saved_by_rule` in one transaction; `columnMigrations` re-runs the file if any column is missing.
- The rule rides `rules_json` as `{auto_save, min_fit, max_missing}`, written by `PUT /v1/saved-searches/{id}/rules` (min_fit 0–100, max_missing 0–50). Intake gates on `Fit.Percent >= min_fit && len(Fit.Missing) <= max_missing`; postings without a fit rating are never intake.
- Deviation from the scope line "source `auto`": `jobs.source` has a CHECK constraint, so intake marks rows with `saved_by_rule = 1` instead (the plan's own design allows the flag). Dedupe is the connector's `(source, board, external_id)` upsert; only rows the run actually created are flagged and counted, so replays save nothing.
- Intake runs in `scheduledSearch` before raw text is stripped, so intake jobs keep the posting's full description. Cap: 20 saves per run (`autoSaveRuleCap`).
- Rule editor and rules summary live on the Automations page (item 40); the jobs list carries the badge and an "Auto-saved" filter chip; schedule history shows "N saved automatically" from `saved_count`.
- Tests: `TestAutoSaveRuleIntakeGatesOnFitAndMissing`, `TestAutoSaveRulesEndpointValidatesAndPersists` (backend), `e2e/automation.spec.js` test 3 stages two catalog postings through the agent routes and asserts exactly one badged save.

## Risks & notes
- Keep intake quiet: no dialogs, no focus stealing; the badge and the Jobs tab are enough.
- Cap saves per run (e.g. 20) so a bad rule cannot flood the database.