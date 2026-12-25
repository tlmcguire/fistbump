# 117. Per-task model routing

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 117; ai.model.triage/tailor/draft settings with fallback, routing selects in Settings)
**Depends on:** the shipped foundations named in Current state.

## Goal
Pick the local model by task: fast model for search triage, careful one for tailoring, extending item 33.

## Current state (verified against `main`)
Item 33 hardware advice ships; one model is used for all tasks.

## Scope
In:
- Per-task model selection in settings; routing table (triage/tailor/draft); hardware-aware defaults.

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
- PUT /v1/settings (model routing).

## Acceptance criteria
- [ ] Each task uses its routed model; defaults follow hardware advice; switching is instant.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
