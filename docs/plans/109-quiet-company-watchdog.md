# 109. Quiet-company watchdog

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 109; quiet boards flagged in Settings from local postings only, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Watchlisted company stopped posting, signaling a hiring freeze.

## Current state (verified against `main`)
Watchlists (25) and company view ship; no posting-activity monitoring.

## Scope
In:
- Track last-posting date per watchlisted company; flag companies quiet for 30+ days.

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
- GET /v1/watchlist/quiet.

## Acceptance criteria
- [ ] Quiet companies are flagged with last-posting date; no external call beyond shipped connectors.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
