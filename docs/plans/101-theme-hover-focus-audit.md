# 101. Theme/hover/focus micro-audit

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 101)
**Depends on:** the shipped foundations named in Current state.

## Goal
Hover-state consistency across the 23 themes, focus-ring thickness per theme, High-Contrast focus rings, and icon-set consistency.

## Current state (verified against `main`)
23 themes ship; hover and focus-ring thickness vary ad hoc; High-Contrast rings unverified.

## Scope
In:
- Per-theme hover/focus token audit; High-Contrast ring pass; icon-set consistency check; fix outliers.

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
- None (renderer only).

## Acceptance criteria
- [x] Every theme has a defined hover and focus-ring token; High-Contrast rings pass contrast checks; icon set is consistent.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.
