# 113. Bullet quantifier

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 113; deterministic placeholder phrases, no AI model call; no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
AI suggests metric placeholders in resume bullets; the user fills the numbers.

## Current state (verified against `main`)
Bullet bank (96) ships; bullets have no metric placeholders.

## Scope
In:
- Detect unquantified bullets; suggest placeholder metrics via local AI; user fills numbers.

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
- POST /v1/bullets/quantify.

## Acceptance criteria
- [ ] Suggestions are placeholders only; user enters every number; no auto-apply.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
