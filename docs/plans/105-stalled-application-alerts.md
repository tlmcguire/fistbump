# 105. Stalled-application alerts

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 105; unit tests, no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
"3 applications stuck 21+ days" notification, pairing with shipped notifications.

## Current state (verified against `main`)
Notifications (15) and activity log (34) ship; no stalled-stage detection.

## Scope
In:
- Detect applications unchanged for 21+ days; notify once per application; respect quiet hours and routing (81).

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
- None (uses notification machinery).

## Acceptance criteria
- [ ] Stalled applications notify once; threshold is configurable; quiet hours suppress non-urgent alerts.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
