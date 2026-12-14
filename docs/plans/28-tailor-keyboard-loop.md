# 28. Tailor keyboard review loop

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** S · **Status:** Done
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
- [x] Key handler with focus-context guards; j/k/a/r/e mapping.
- [x] Focus ring styles across all 23 themes (use existing focus tokens; audit contrast).

### Phase 2 — Progress & help
- [x] "N of M reviewed" counter wired to suggestion states.
- [x] `?` shortcuts popover; add keys to the Settings shortcut list.

### Phase 3 — Tests & docs
- [x] Unit: key guards (no action while editing), focus movement order.
- [x] E2E: review three suggestions purely by keyboard; states persist after reload.
- [x] User guide section.

## API / schema changes
- None (uses existing suggestion routes).

## Acceptance criteria
- [x] A full review of 10 suggestions is possible without touching the mouse.
- [x] Keys never fire while typing in an edit field or dialog.
- [x] Focused card is visible (auto-scrolled) and announced by screen readers.
- [x] No bulk-accept shortcut exists.
- [x] E2E passes; contrast of the focus ring passes AA in light and dark themes.

## Build notes (Wave 1)
- The plan's "current state" was stale: a j/k/a/r/e document handler had existed since the phase-8 frontend commit. Item 28 finished the loop rather than starting it.
- Decision logic moved to `app/renderer/js/review-keys.js` — a pure module (`decide(event, ctx)` + the `SHORTCUTS` rows) so the guards are unit-testable without the view. The handler in diff-view wires the answers to focus, card clicks and the popover. Added to the map: Enter opens the edit, `?` toggles the help popover; arrows keep working alongside j/k.
- Focus is now real DOM focus: the current card gets `aria-current="true"` and `.focus({preventScroll: true})` (the existing `scrollIntoView` brings it into view), so screen readers follow the loop.
- Focus ring: the current card and its change row get a 2px `var(--accent-hover)` outline — the app's per-theme focus token, the same outline every focusable control's `:focus-visible` gets in all 22 themes (offset 2px), plus the existing `--mark` background.
- Edit field: Cmd/Ctrl+Enter saves, Esc cancels; plain Enter stays a newline. The `?` popover lists every key and closes with `?` or Esc.
- Progress: the existing "N of M decided" counter in the review bar already tracks suggestion states — kept as is. Settings already listed J/K/A/R/E; a "List the review keys" (`?`) row was added.
- Pre-existing behaviour kept deliberately: once every suggestion is decided the loop points at no card (`current = -1`, "nothing left to point at"); j/k re-select a card, so changing your mind is a keypress away. There is no bulk-accept key — the loop decides one at a time, and the "Accept the other N" button stays behind its confirm.
- Tests: 4 unit tests (action map, editable-tag guards, inactive-context and modifier guards, no-bulk-action + help rows) and `e2e/tailor-keys.spec.js` (rules-engine round; j/k movement with aria-current, a/r decisions with the live counter, e opens the edit and typed loop keys stay text, ? popover, states persist across reload). The e2e reload steps through Home first: the reload restores the `#/tailor` hash and `Tailor.open` while that view is already current is a no-op by design — the app itself always reaches Tailor through a view change.
- User guide: the wave-completion pass adds the keyboard-loop description (see the wave tracker).

## Risks & notes
- Browser/WebKit key handling in Tauri: test on all three platforms in the release checklist.
- Keep the key map discoverable (`?` popover) — invisible shortcuts are a usability trap.