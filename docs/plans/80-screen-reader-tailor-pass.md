# 80. Screen-reader pass for AI streaming and the tailor loop

**Wave:** unsequenced (brainstorm round 3) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/a11y-tailor`
**Depends on:** [28](28-tailor-keyboard-loop.md) (the J/K/A/R/E loop) and item 30 (streamed drafts). Renderer-only: no backend change, no migration, no new dependency.

## Goal
Make the tailor review something a screen-reader user can complete without a pointer and without guessing: streamed text is read out politely in sentences, every accept / reject / edit is announced with the running count, focus is always somewhere sensible, and nothing depends on colour alone. Target: WCAG 2.1 AA.

## Current state (audit, verified 2026-12-20)
The review view is `app/renderer/views/diff-view/diff-view.js` (the "Tailor" view); keys are in `app/renderer/js/review-keys.js`; `ui.js` had toasts (`role="status"`) but no announcer. Audit table:

| # | Finding | WCAG | Status |
|---|---------|------|--------|
| 1 | No shared announcer; each view hand-rolled `role="status"` regions | 4.1.3 | Fixed: `UI.announce(text, {assertive})`, two hidden live regions made on first use |
| 2 | The wait screen (`.writing`) was `role="status"` and its elapsed-seconds counter ticked every second inside it, so a screen reader re-read it every second | 4.1.3 | Fixed: not a live region; "Writing suggestions with the …" is announced once per round |
| 3 | Streamed draft text was never announced (`#draft-stream` is `aria-live="off"`) | 4.1.3 | Fixed: `StreamSpeech` (`js/stream-speech.js`) reads finished sentences only, first at once, then at most one message per 2.5 s, part named once, unfinished tail on completion |
| 4 | Stall warnings (25 s, 90 s) only appeared visually | 4.1.3 | Fixed: announced once per level (the 90 s one assertively) |
| 5 | Round finished: the wait screen vanished and focus dropped to the page | 2.4.3 | Fixed: "N changes to review" announced and focus moves to the first pending card, only when focus was on the page or in the view |
| 6 | Cards were `<aside>` landmarks, one per change, named "…: suggested change" with no state | 1.3.1, 4.1.2 | Fixed: `role="group"`, name ends with the state ("To review", "Accepted", "Rejected", "Edited by you") and updates |
| 7 | Accept / Reject / Edit names were "Accept A" (the `<kbd>` was read) and identical on every card | 2.4.6, 2.5.3 | Fixed: "Accept change 3" etc. (the visible word is at the start), `aria-keyshortcuts`, `<kbd>` hidden from the name |
| 8 | Accept / Reject were not announced; a decision only changed the visible count | 4.1.3 | Fixed: "Accepted. 3 of 12 decided", the same for Reject and a saved edit; a failed save says so, assertively |
| 9 | After deciding the last card the pressed button was removed and focus fell to the page | 2.4.3 | Fixed: the last decision moves focus to **Build tailored resume** and says "All decided…"; otherwise focus stays on, or moves to, a card |
| 10 | Edit: Save, Cancel and Esc removed the textarea and dropped focus | 2.4.3 | Fixed: focus returns to the card; "Edit saved…" / "Edit canceled" announced |
| 11 | The shortcuts popover (`role="dialog"`) opened without taking focus, had no visible control, and closing lost the place | 2.1.1, 2.4.3 | Fixed: a "Keyboard shortcuts" button (`aria-expanded`, `aria-haspopup`); opening focuses the list, closing returns focus to where it was |
| 12 | The fit meter was `aria-live="polite"` and its number counts up frame by frame, so it would be read many times a second | 4.1.3 | Fixed: not live; the count is announced with each decision instead |
| 13 | Added words were shown by highlight colour alone (removed words had a strike) | 1.4.1 | Fixed: added words underlined; hidden "(added)" / "(removed)" after each mark for screen readers |
| 14 | Failed round | 4.1.3 | Already fine: the problem panel is `role="alert"` and is inserted when the round fails |
| 15 | Dialogs (`UI.ask` / `alert`) | 2.4.3 | Already fine: native `<dialog>` with `showModal`, focus restored to the opener on close |
| 16 | Visible focus | 2.4.7 | Already fine: 2 px `--accent-hover` ring on the current card; added `:focus-visible` rings on the card and the shortcuts list |
| 17 | Contrast | 1.4.3 | Checked in the e2e on the default theme: `.t3-note-k`, `.t3-count`, the card buttons, the shortcuts button and the hint are all ≥ 4.5:1. Not run across all 23 themes |
| 18 | Reduced motion | 2.3.3 | Already fine: `UI.motion()` gates scrolling, plays and counts; `.draft-card` animation is off under `prefers-reduced-motion` (asserted in the e2e) |
| 19 | Single-letter shortcuts in screen-reader browse mode | 2.1.1 | Deferred by nature: NVDA and JAWS intercept letters in browse mode. Everything the letters do is also reachable with Tab to the buttons (documented in the user guide); a "focus mode" hint is not added |
| 20 | Contrast and screen-reader output in the other 22 themes; a real NVDA / JAWS / VoiceOver run | — | Deferred: not tested here (see Risks) |

## Scope
In: the announcer, the throttled stream read-out, names / roles / state, focus management, the shortcuts button, the non-colour mark, es / fr / de strings, the e2e, docs.
Out: the Changes / Edit / PDF tabs after the tailored resume is built (already a tablist with arrow keys), the Cover-letter drafts view, other views' status lines.

## Design
- `UI.announce(text, {assertive})` writes to a hidden `role="status"` (or `role="alert"`) region: cleared, then set 30 ms later so a repeated sentence is read again; cleared after 12 s. Callers pass sentences already translated with `I18n.t`, once per event.
- `StreamSpeech.create({say, wait})` is pure (timer injected) and unit tested: `push(key, label, fullTextSoFar)`, `flush()`, `reset()`.
- Announcements are English keys with `{0}` patterns in es / fr / de, so the existing translator and parity test cover them.

## Phases & tasks
- [x] Audit and write the table above.
- [x] `UI.announce`, `StreamSpeech`, wiring in the tailor view, focus fixes, names and roles, non-colour marks.
- [x] es / fr / de strings (identical keys; `npm test` enforces parity).
- [x] `app/tests/stream-speech.test.js` and `e2e/tailor-a11y.spec.js` (keyboard-only loop, live-region text, focus and names after each step, contrast, streaming read-out, reduced motion).
- [x] User guide note, backlog note.

## API / schema changes
None.

## Acceptance criteria
- [x] The whole review (move, accept, reject, edit, save, cancel, help, build) is done with the keyboard, and after each step the live region says what happened and focus is on a sensible control.
- [x] Streamed text is announced in sentence-sized chunks, never per token; the wait screen is not a live region.
- [x] Every control in the loop has a role and a name that contains its visible label; state is in the card's name, not only its colour.
- [x] `npm test` and the Playwright suite pass.

## Risks & notes
- Not verified with a real screen reader. Live-region behaviour differs between NVDA, JAWS, VoiceOver and Narrator (VoiceOver in particular can drop a status message that arrives with a focus change); the announcement texts and focus order are asserted, the spoken result is not.
- Announcing the next card's name (focus) and the decision message together can queue; both are short by design.
- The streamed text is the model's own and is not translated.
