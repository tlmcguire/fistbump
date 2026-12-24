# 112. Offer decision tracker

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 112; offer deadlines and countdown in the tracker Offers panel, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Expiration countdowns, decision deadlines, and a multi-offer matrix, extending shipped offer comparison.

## Current state (verified against `main`)
Offer comparison (65) and job-vs-job compare (83) ship; no deadlines or matrix.

## Scope
In:
- Deadline fields on offers; countdown on Home; multi-offer matrix view.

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
- GET /v1/offers (deadline fields).

## Acceptance criteria
- [ ] Deadlines countdown correctly; matrix compares all offers side by side; no data leaves the machine.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
