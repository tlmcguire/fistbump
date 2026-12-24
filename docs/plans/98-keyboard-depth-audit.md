# 98. Keyboard-depth audit

**Wave:** unsequenced (promoted from the backlog in `planned-features.md`) · **Effort:** S · **Status:** Shipped (item 98; Keyboard.step/stack, context-menu Home/End and Left/Right, omnibox Home/End, e2e flow)
**Depends on:** the shipped foundations named in Current state.

## Goal
Arrow navigation in menus/lists/dialogs, Escape layering (palette > dialog > menu), focus traps, and focus-visible coverage on every interactive control.

## Current state (verified against `main`)
13 focus-visible rules exist; arrow/Escape layering is partial and unverified across menus, lists, and dialogs.

## Scope
In:
- Audit every menu, list, dialog, and the command palette; document and fix gaps; verify ⌘F and window-state restore across platforms/monitors.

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
- None (renderer only).

## Acceptance criteria
- [ ] Every interactive control has a visible focus ring; Escape closes the topmost layer only; arrow keys move in all lists/menus; focus traps hold in dialogs.
- [ ] `go test ./...`, `npm test` pass; e2e covers the main flow.
