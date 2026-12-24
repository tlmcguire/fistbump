# 123. Estimated pay band for silent postings

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 123; job page; no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
When a listing omits pay, estimate a range from role + location using local cost/BLS data, clearly labeled "estimated".

## Current state (verified against `main`)
Cost package and item 41 pack ship; silent postings show no pay.

## Scope
In:
- Estimate band from role + location via pack/cost data; label "estimated" everywhere.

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
- POST /v1/cost (estimated band field).

## Acceptance criteria
- [ ] Band is labeled estimated with source+vintage; never shown as listed pay; deterministic.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
