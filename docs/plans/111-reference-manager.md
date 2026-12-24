# 111. Reference manager

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 111; references on the job page, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
References, who got which resume version, and contact notes, extending item 34's activity log.

## Current state (verified against `main`)
Activity log (34) ships; no reference store.

## Scope
In:
- Reference store (name, contact, resume versions shared, notes); link references to applications.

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
- GET/POST /v1/references.

## Acceptance criteria
- [ ] References link to applications and resume versions; notes stay local; included in JSON export.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
