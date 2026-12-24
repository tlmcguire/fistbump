# 131. Advanced search operators

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 131; unit tests, no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Boolean, site, and skill operators in the search bar to narrow queries precisely.

## Current state (verified against `main`)
No operator syntax exists today.

## Scope
In:
- Parse AND/OR/NOT, site:, and skill: operators; show parsed query; deterministic matching.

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
- POST /v1/search (operator query).

## Acceptance criteria
- [ ] Operators narrow results deterministically; unparseable queries fall back to plain text; parsed query is shown.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
