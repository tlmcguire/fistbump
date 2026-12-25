# 121. Timezone-safe interview scheduling

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 121; IANA timezone scheduling stored as UTC, next-interview countdown, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Schedule remote interviews with correct timezone handling and a prep countdown, distinct from .ics import.

## Current state (verified against `main`)
Item 77 .ics import creates tracker entries; no scheduling or countdown.

## Scope
In:
- Schedule interviews with IANA timezones; prep countdown on Home; convert display to local time.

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
- POST /v1/applications/{id}/interviews.

## Acceptance criteria
- [ ] Times convert correctly across timezones; countdown fires once; .ics import still works.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
