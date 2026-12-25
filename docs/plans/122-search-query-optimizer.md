# 122. Search query optimizer

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 122; drop-one-keyword variants of saved searches, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Suggest queries that would have matched jobs you missed, from own saved searches and seen listings.

## Current state (verified against `main`)
Saved searches and seen listings ship; no missed-match analysis.

## Scope
In:
- Compare seen listings against saved queries; suggest query edits that would have matched; show evidence.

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
- GET /v1/search/optimizer.

## Acceptance criteria
- [ ] Suggestions cite the missed listings they would have matched; no model call; user applies suggestions manually.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
