# 133. Customizable keyboard shortcuts

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** M · **Status:** Shipped (item 133; unit tests, no e2e flow yet)
**Depends on:** the shipped foundations named in Current state.

## Goal
Rebind keybindings for common actions for power users.

## Current state (verified against `main`)
No shortcut remapping exists; shortcuts are hard-coded.

## Scope
In:
- Shortcut settings with capture and conflict detection; persist per action.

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
- PUT /v1/settings (shortcuts).

## Acceptance criteria
- [ ] Rebinding takes effect immediately; conflicts are flagged; defaults restore cleanly.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
