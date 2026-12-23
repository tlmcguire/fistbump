# 134. Pico tone & verbosity setting

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 134)
**Depends on:** the shipped foundations named in Current state.

## Goal
Choose how much Pico speaks and how chatty he is, from quiet to lively.

## Current state (verified against `main`)
No tone/verbosity setting exists.

## Scope
In:
- Quiet/standard/lively verbosity setting; gates Pico toasts and hints.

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
- PUT /v1/settings (pico verbosity)

## Acceptance criteria
- [x] Quiet suppresses non-essential Pico speech; lively restores all; setting persists.
- [x] `go test ./...`, `npm test` pass; e2e covers the main flow.
