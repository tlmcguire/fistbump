# 103. Scam-posting heuristics

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 103)
**Depends on:** the shipped foundations named in Current state.

## Goal
Free-mail domains, "training fee" language, and company-domain mismatch produce a local warning chip.

## Current state (verified against `main`)
Item 66 covers scam heuristics partially; free-mail and domain-mismatch checks are not all present.

## Scope
In:
- Add free-mail domain, training-fee, and company-domain-mismatch heuristics to the item 66 flag set.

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
- Extends item 66 flag API.

## Acceptance criteria
- [x] Each heuristic flags independently with a reason; no network call to check domains.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.
