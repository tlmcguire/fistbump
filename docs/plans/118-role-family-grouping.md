# 118. Role-family grouping

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 118; grouped in the renderer, not by a ?group= parameter; no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Group the tracker and response analytics by role family (engineer / analyst / manager).

## Current state (verified against `main`)
Tracker and response analytics (37) are ungrouped.

## Scope
In:
- Role-family taxonomy from titles; group tracker and analytics views by family.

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
- GET /v1/applications?group=role_family.

## Acceptance criteria
- [ ] Grouping is deterministic from titles; unmapped roles fall into "Other"; analytics totals unchanged.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
