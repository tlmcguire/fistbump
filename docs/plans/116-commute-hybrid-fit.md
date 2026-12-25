# 116. Commute / hybrid-fit filter

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 116; max-commute and max-hybrid-days filters in search, resolved from home location via places)
**Depends on:** the shipped foundations named in Current state.

## Goal
Filter results by real commute time from home and hybrid-days fit, built on the places package.

## Current state (verified against `main`)
Places package ships; no commute or hybrid-days filter.

## Scope
In:
- Commute-time estimate from home location; hybrid-days fit filter in Find; deterministic, local.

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
- POST /v1/search (filter params)

## Acceptance criteria
- [ ] Filters narrow results by commute and hybrid fit; estimates are labeled; no network call per result.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
