# 124. Company culture red-flag chips

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 124; Go and unit tests, no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Deterministic scan of posting text for toxic/pay-bait phrasing ("fast-paced", "wear many hats", "up to $X/hr" with no floor) with a "why flagged" chip.

## Current state (verified against `main`)
Item 66 flags scams; culture phrasing is not flagged.

## Scope
In:
- Culture-phrase heuristics with "why flagged" chip on job detail and results; shares item 66 mechanism.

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
- Extends item 66 flag API.

## Acceptance criteria
- [ ] Each chip cites the matched phrase; no flag without a match; local and deterministic.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
