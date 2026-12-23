# 126. Manual application batch queue

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 126)
**Depends on:** the shipped foundations named in Current state.

## Goal
Select several results and queue fit-checks + tailored-resume drafts in one pass, reviewed as a group, extending auto-tailor queue (16).

## Current state (verified against `main`)
Auto-tailor queue (16) ships; no deliberate bulk queue.

## Scope
In:
- Multi-select results; queue fit-checks and drafts; group review with accept/reject per item.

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
- POST /v1/batch-queue.

## Acceptance criteria
- [x] Queued items process in order; group review shows all results; nothing applies without approval.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.
