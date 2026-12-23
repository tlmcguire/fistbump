# 125. Demo / sample-data mode

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 125)
**Depends on:** the shipped foundations named in Current state.

## Goal
"Explore with example jobs" seeds a clearly-marked scratch set so newcomers see a populated tailor, tracker, and intel page before their first real search.

## Current state (verified against `main`)
First-run wizard (29) ships; no sample data.

## Scope
In:
- Seed scratch data set, clearly marked; one-click clear; never mixed with real data.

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
- POST /v1/demo/seed, POST /v1/demo/clear.

## Acceptance criteria
- [x] Demo data is visibly marked; clear removes only demo data; real data untouched.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.
