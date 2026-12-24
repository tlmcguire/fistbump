# 102. Sketchy "AI trainer" gig detection

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 102; unit tests, no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Flag postings claiming to "train AI" or "rate conversations" that are really sketchy: unverifiable employers, pay-bait ("up to $X/hr"), upfront payment or sensitive-info requests, sexual/offensive content rating.

## Current state (verified against `main`)
Item 66 red flags cover scams generally; AI-trainer-specific heuristics do not exist.

## Scope
In:
- Deterministic heuristics plus optional local-AI classification; warning chip on job detail and search results with "why flagged" transparency.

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
- GET /v1/jobs/{id}/flags (extends item 66).

## Acceptance criteria
- [ ] Flagged AI-trainer postings show a chip with reasons; no flag without a matched heuristic; chip is local and deterministic.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
