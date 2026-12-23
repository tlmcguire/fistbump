# 115. Mascot states

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 115)
**Depends on:** the shipped foundations named in Current state.

## Goal
Pico reacts to tracker/automation events (interview countdown, digest ready).

## Current state (verified against `main`)
Pico milestone toasts exist; no event-driven states.

## Scope
In:
- Pico poses for interview countdown, digest ready, and goal streak events; respects sound/motion settings.

Out:
- Anything requiring a new service, account, or listing scraping; anything that auto-applies an AI edit without user approval.

## Design
- Local-first, deterministic-first, opt-in AI. All figures render with source + vintage where data is external.
- Build on the shipped foundations named above; no new backend package unless the scope needs one.

## Phases & tasks
### Phase 1 — Core
- [x] Implement the scope above on the shipped foundations.
- [x] Go tests (backend) and `app/tests` (renderer) covering the acceptance criteria.

### Phase 2 — Surface + polish
- [x] Wire the renderer surface and i18n (de/fr/es) for new strings.
- [x] e2e test for the main user flow.

## API / schema changes
- None (renderer only).

## Acceptance criteria
- [x] Pico reacts to the three events; poses are theme-safe; reduced motion disables animation.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.
