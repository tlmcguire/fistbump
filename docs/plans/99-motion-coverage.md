# 99. Motion coverage verification

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 99; countValue overshoot on transient counts, queue arrival highlight, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Verify countTo coverage across all stats, add slight overshoot on transient surfaces (menus/toasts/dialogs), and a soft highlight on rows arriving from the auto-tailor queue.

## Current state (verified against `main`)
countTo exists on some stats; transient surfaces have no overshoot; queue arrivals are unhighlighted.

## Scope
In:
- Coverage pass over all stats; overshoot tokens for menus/toasts/dialogs; arrival highlight for auto-tailor queue rows; all reduced-motion aware.

Out:
- Anything requiring a new service, account, or listing scraping; anything that auto-applies an AI edit without user approval.

## Design
- Local-first, deterministic-first, opt-in AI. All figures render with source + vintage where data is external.
- Build on the shipped foundations named above; no new backend package unless the scope needs one.

## Phases & tasks
### Phase 1 — Core
- [ ] Implement the scope above on the shipped foundations.
- [ ] Go tests (backend) and `app/tests` (renderer) covering the acceptance criteria.

### Phase 2 — Surface + polish
- [ ] Wire the renderer surface and i18n (de/fr/es) for new strings.
- [ ] e2e test for the main user flow.

## API / schema changes
- None (renderer only).

## Acceptance criteria
- [ ] Every stat uses countTo or a documented exception; reduced motion disables overshoot and highlights; no layout shift from motion.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
