# 16. Auto-tailor queue

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** M · **Status:** Done
**Depends on:** [14](14-saved-search-auto-refresh.md) — scheduler and event bus. Uses the existing revisions machinery (`backend/internal/api/revisions.go`).

## Goal
Every new high-fit job can be queued for tailoring in one click (or automatically): the local engine generates draft revisions while the user does something else, and reviews them later in bulk. The user still accepts or rejects every suggestion — the queue only pre-runs the generation step.

## Current state (verified 2026-12-13)
- Revisions run one at a time in a background goroutine with `queued/running/done/failed/canceled` status; the renderer polls once a second.
- The rules engine needs no model; local and remote engines exist behind the same `Provider` interface.
- Nothing batches revisions: one job = one click today.

## Scope
In:
- A queue endpoint that enqueues tailoring for many jobs at once, respecting the existing one-round-at-a-time rule.
- A `revisions.source` column (`manual` or `auto`) so auto rounds are labeled.
- Settings: auto-tailor threshold (min fit %) and engine choice; auto-tailor runs off the scheduler from item 14.
- Renderer: "Queue all new (fit ≥ X)" button on search results and saved jobs; a queue tray showing pending/auto rounds.
Out:
- Auto-accepting suggestions — never. Every suggestion still needs a human decision (PRODUCT.md principle 1).
- Auto-export or auto-track from the queue.

## Design
- `POST /v1/revisions/queue` `{job_ids, engine?}` → enqueues one revision per job (skipping jobs that already have a non-failed revision), returns `202` with the list.
- The scheduler (item 14) can call the same enqueue path for jobs flagged `new` by a saved-search run whose fit passes `automation.auto_tailor_min_fit`.
- Engine choice: `rules` always available; `local`/`remote` only when configured and ready — otherwise fall back to rules and label it, matching existing fallback behavior.
- The queue tray lists auto rounds with engine badges; opening one goes to the existing diff review.

## Phases & tasks

### Phase 1 — Backend
- [x] `revisions.source` column (migration) + api.md/models update.
- [x] `POST /v1/revisions/queue` with dedupe (no second round for a job with a live revision).
- [x] Scheduler hook: after a `saved-search-run`, enqueue tailoring for new jobs above the fit threshold when `automation.auto_tailor` is on.

### Phase 2 — Renderer
- [x] "Queue all new" control on Discover results and Saved jobs; shows count and fit threshold.
- [x] Queue tray (sidebar or Jobs tab): pending/auto rounds, engine badge, click to review.
- [x] Settings: auto-tailor toggle, min-fit slider, engine picker (disabled options explain why).

### Phase 3 — Tests and docs
- [x] Unit: queue dedupe, source labeling, threshold gating.
- [x] E2E: queue 3 jobs with the rules engine; all finish `done`; suggestions are all `pending`.
- [x] Update api.md, schema.md, user guide.

## Build notes (Wave 1)
- Migration `034_revision_source.sql` adds `revisions.source` (default `manual`), registered in `columnMigrations`. `models.Revision.Source` carries it; `store.CreateRevision` takes the source and `store.HasLiveRevision` backs the dedupe.
- `POST /v1/revisions/queue` `{job_ids (1–50), engine?}` shares one enqueue path (`queueRounds`) with the scheduler hook: one revision per job, live rounds and unknown jobs and in-request repeats are skipped (returned in `skipped`, never errors), rounds run one at a time through the existing runner, and the engine order falls back to rules when a model is not ready.
- Scheduler hook (`autoTailorIntake`, saved_search_schedule.go): after the auto-save rule intake, jobs intake by that run queue themselves when `automation.auto_tailor` is on and their fit is at or above `automation.auto_tailor_min_fit` (clamped 0–100), capped at 10 per check, engine from `automation.auto_tailor_engine`. Rounds are labeled `auto`. Intake is rule-gated, so the queue composes with item 17: no rule, no intake, no auto rounds.
- Renderer deviations, deliberate: Discover results are postings, not jobs, and the queue takes job ids — intake stays the rule's job, so the manual control lives where jobs exist: a "Queue tailoring" bulk action on selected jobs in the jobs list (result alert counts queued vs skipped). The queue tray is the Automations page's auto-tailor section: recent auto rounds over rule-intaked jobs with engine, status and a Review link into the job page. The queue settings (toggle, fit slider, engine picker) live on the Automations page beside the other automation controls; the engine picker offers all four engines with a note that unready engines fall back to rules, instead of disabling options.
- Settings keys: `automation.auto_tailor` (off/on, default off), `automation.auto_tailor_min_fit` (int, default 70), `automation.auto_tailor_engine` (auto/local/remote/rules, default auto).
- Tests: `TestRevisionQueueDedupesLiveJobs`, `TestRevisionQueueValidation`, `TestAutoTailorHookGating` (off → nothing; below threshold → nothing; at/above → one `auto` round, done, suggestions all pending; cap 10). E2E test 5 queues three jobs with the rules engine, asserts every round done with pending suggestions, and checks the Automations controls write through to settings. `go test ./...`, `npm test` (85) and e2e green.
- User guide: the wave-completion pass adds the Automations page description covering rules and the queue (see the wave tracker).

## API / schema changes
- `POST /v1/revisions/queue`.
- `revisions.source` column (migration).
- Settings: `automation.auto_tailor` (bool), `automation.auto_tailor_min_fit` (int 0–100), `automation.auto_tailor_engine`.

## Acceptance criteria
- [x] Queuing N jobs creates N revisions, none duplicated for a job with a live round.
- [x] Auto-tailored rounds are labeled `auto` and use rules when no model is ready.
- [x] No suggestion is ever accepted, edited, or exported without user action.
- [x] With auto-tailor off, the scheduler enqueues nothing.
- [x] `go test ./...` and e2e pass.

## Risks & notes
- Local model rounds are slow; keep the queue sequential and let the user cancel any round (existing cancel route).
- Guard against queue floods: cap automatic enqueues per search run (e.g. 10).