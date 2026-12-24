# 106. Personal skill-gap trend

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 106; by the month each tracked job was saved, in the applications stats; no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Missing skills across searches over time, turning into learning priorities, extending item 37.

## Current state (verified against `main`)
Item 37 response-rate analytics ship; skill-gap is a snapshot, not a trend.

## Scope
In:
- Track missing skills per search run over time; show trend and top learning priorities on the intelligence page.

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
- GET /v1/intelligence/skill-gap-trend.

## Acceptance criteria
- [ ] Trend shows missing skills over time from own data only; priorities are deterministic counts, not model guesses.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
