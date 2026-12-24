# 127. Application deadline & portal notes

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 127; no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Per-application portal link, deadline, and "last touched" reminder, surfaced in Home's "what needs you".

## Current state (verified against `main`)
Home agenda (58) ships; applications have no portal link or deadline.

## Scope
In:
- Portal link + deadline fields on applications; "last touched" reminder in Home agenda.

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
- PUT /v1/applications/{id} (portal/deadline fields).

## Acceptance criteria
- [ ] Deadlines surface in Home agenda; portal links open safely; last-touched updates on activity.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
