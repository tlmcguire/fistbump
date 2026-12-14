# 16. Auto-tailor queue

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** M · **Status:** Planned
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
- [ ] `revisions.source` column (migration) + api.md/models update.
- [ ] `POST /v1/revisions/queue` with dedupe (no second round for a job with a live revision).
- [ ] Scheduler hook: after a `saved-search-run`, enqueue tailoring for new jobs above the fit threshold when `automation.auto_tailor` is on.

### Phase 2 — Renderer
- [ ] "Queue all new" control on Discover results and Saved jobs; shows count and fit threshold.
- [ ] Queue tray (sidebar or Jobs tab): pending/auto rounds, engine badge, click to review.
- [ ] Settings: auto-tailor toggle, min-fit slider, engine picker (disabled options explain why).

### Phase 3 — Tests and docs
- [ ] Unit: queue dedupe, source labeling, threshold gating.
- [ ] E2E: queue 3 jobs with the rules engine; all finish `done`; suggestions are all `pending`.
- [ ] Update api.md, schema.md, user guide.

## API / schema changes
- `POST /v1/revisions/queue`.
- `revisions.source` column (migration).
- Settings: `automation.auto_tailor` (bool), `automation.auto_tailor_min_fit` (int 0–100), `automation.auto_tailor_engine`.

## Acceptance criteria
- [ ] Queuing N jobs creates N revisions, none duplicated for a job with a live round.
- [ ] Auto-tailored rounds are labeled `auto` and use rules when no model is ready.
- [ ] No suggestion is ever accepted, edited, or exported without user action.
- [ ] With auto-tailor off, the scheduler enqueues nothing.
- [ ] `go test ./...` and e2e pass.

## Risks & notes
- Local model rounds are slow; keep the queue sequential and let the user cancel any round (existing cancel route).
- Guard against queue floods: cap automatic enqueues per search run (e.g. 10).