# 130. Multi-track / parallel job searches

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** L · **Status:** Shipped (item 130; concept tracks grouping saved searches)
**Depends on:** the shipped foundations named in Current state.

## Goal
Run and keep separate several searches ("senior backend" and "staff platform") with their own saved queries, results, and stats.

## Current state (verified against `main`)
Saved searches ship; no multi-track support.

## Scope
In:
- Track concept grouping saved searches, results, and stats; switch tracks; per-track Home stats.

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
- GET/POST /v1/tracks.

## Acceptance criteria
- [ ] Tracks isolate queries, results, and stats; switching is instant; existing searches migrate to a default track.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
