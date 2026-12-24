# 129. Interview outcome & lessons journal

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 129; journal entries on the job page, lessons in the prep pack, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Record what happened in each interview, the feedback received, and lessons for the next round, distinct from prep questions.

## Current state (verified against `main`)
Reflections (49) and prep questions ship; no outcome journal.

## Scope
In:
- Journal entry per interview event (outcome, feedback, lessons); shown on job page and in prep pack.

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
- GET/POST /v1/applications/{id}/journal.

## Acceptance criteria
- [ ] Entries link to one interview event; lessons appear in the next prep pack; local and exportable.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
