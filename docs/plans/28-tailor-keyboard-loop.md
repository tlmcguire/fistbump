# 28. Tailor keyboard review loop

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** S · **Status:** Planned
**Depends on:** nothing. Renderer-only, inside `app/renderer/views/diff-view/diff-view.js`.

## Goal
Review suggestions without touching the mouse: J/K move between cards, A accepts, R rejects, E edits, Enter opens the edit field, and the loop shows progress ("3 of 12 reviewed"). The core payoff of the app becomes as fast as the typing the user already does.

## Current state (verified 2026-12-13)
- `ui-critique-notes.md` flags the missing keyboard flow (J/K, A/R/E) as a P1 issue; still unbuilt.
- diff-view has some keydown handling (custom prompt, iterate input, tablist) but no review-loop keys.
- Suggestion states (pending/accepted/rejected/edited) and the accept/reject/edit routes already exist.

## Scope
In:
- Global review keys while the Suggestions workspace is focused: `j`/`k` (or ↓/↑) move focus between suggestion cards; `a` accept; `r` reject; `e` open inline edit; `Enter`/`Esc` inside edit.
- A focus ring styled per theme (WCAG 2.4.7) and auto-scroll to the focused card.
- Progress indicator: "N of M reviewed" with a skip-all-remaining guard (see risks).
- A shortcuts help popover (`?`) listing the keys.
Out:
- Mouse-free full tailoring (export still needs clicks) — acceptable.
- Changing accept/reject semantics or the diff rendering.

## Design
- Keys bind on the workspace container, disabled while an input/textarea/dialog has focus, so typing in edits never triggers actions.
- Focus is a real DOM focus (`tabindex="-1"` + `.focus()`), so screen readers follow along; the focused card gets `aria-current`.
- "Accept all remaining" stays behind an explicit confirm (the critique warned it invites rubber-stamping); the keyboard loop deliberately has no bulk-accept key.

## Phases & tasks

### Phase 1 — Keys & focus
- [ ] Key handler with focus-context guards; j/k/a/r/e mapping.
- [ ] Focus ring styles across all 23 themes (use existing focus tokens; audit contrast).

### Phase 2 — Progress & help
- [ ] "N of M reviewed" counter wired to suggestion states.
- [ ] `?` shortcuts popover; add keys to the Settings shortcut list.

### Phase 3 — Tests & docs
- [ ] Unit: key guards (no action while editing), focus movement order.
- [ ] E2E: review three suggestions purely by keyboard; states persist after reload.
- [ ] User guide section.

## API / schema changes
- None (uses existing suggestion routes).

## Acceptance criteria
- [ ] A full review of 10 suggestions is possible without touching the mouse.
- [ ] Keys never fire while typing in an edit field or dialog.
- [ ] Focused card is visible (auto-scrolled) and announced by screen readers.
- [ ] No bulk-accept shortcut exists.
- [ ] E2E passes; contrast of the focus ring passes AA in light and dark themes.

## Risks & notes
- Browser/WebKit key handling in Tauri: test on all three platforms in the release checklist.
- Keep the key map discoverable (`?` popover) — invisible shortcuts are a usability trap.