# 75. Kanban-style stage board

**Wave:** unsequenced (promoted from the "Brainstorm round 4" backlog) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/kanban-board`
**Depends on:** nothing hard — it builds on the shipped Tracker ([34](34-application-activity-log.md)'s activity log, bulk status, archive scopes). Complements the Tracker table; it does not replace it.

## Goal
A drag-and-drop board that groups applications by stage — Saved, Applied, Interviewing, Offered, Rejected — so the shape of a search is visible at a glance, with a Table / Board toggle in the Tracker header. Renderer-only: moving a card is exactly the table's stage change.

## Current state (verified 2026-12-20)
- `app/renderer/views/tracker/tracker.js` renders one table; the stage is a `<select>` per row whose handler calls `save(app, "status", …)` (one `PUT /v1/applications/{id}`, old value restored on failure), then redraws and dispatches `fistbump:applications`.
- Stages are the fixed list `Saved, Applied, Interviewing, Offered, Rejected`; the server validates the value and writes the `status` event ("Saved → Applied") in the same transaction (item 34). Applied also fills `date_applied` server-side.
- The Tracker already has Active/Archived/All scopes (server-side), a search box, stage filter chips, and a "needs you today" strip.
- Preferences live in `window.Prefs` (`app/renderer/js/prefs.js`), kept in local storage.

## Scope
In:
- A Table / Board toggle in the Tracker toolbar; the choice is remembered in prefs (`trackerView`).
- One column per stage with a count; cards show company, title, next-step date with an Overdue / Due today marker, an Archived tag, and an "Open application" button (the job page).
- Moving a card by mouse drag, or by keyboard: focus a card, then **Shift + Left/Right** or the card's **Move to…** menu. Plain arrows move focus between cards and columns; Enter opens the application.
- The board honours the existing scope, search and stage chips (chips narrow the columns).
- Narrow windows: the board scrolls sideways.
Out:
- Reordering cards within a column (the order is the table's due-first order; there is no stored rank).
- Bulk selection on the board (selection stays a table feature).
- Any API, schema or migration change.

## Design
- **One update path.** `moveStage(app, stage)` calls the same `save(app, "status", stage, …)` as the row select, then redraws and fires `fistbump:applications` — so the activity log, notifications and the server's validation are unchanged. No optimistic move: the card moves when the PUT succeeds; on failure it stays and the error shows in the status line.
- **Drag** uses native HTML5 drag-and-drop on the card and drop on the whole column (an empty column is a target). No dependency.
- **Keyboard** needs no drag: every card is a focus stop; Move to… is a native select. After a move, focus returns to the card in its new column and the status line (a live region) says "Moved Acme to Applied."
- **Code** lives in new functions in one new region of `tracker.js` (plus a few lines in `draw`), so it merges cleanly with the other Tracker work.
- **CSS** in `v3.css` uses only theme tokens (`--paper`, `--paper-2`, `--ink`, `--mark`, `--urgent`, stage colours as the table's stage select); the only motion is a short "pop" on the moved card, off under reduced motion.
- **i18n** strings for es, fr and de with identical keys.

## Phases & tasks
### Phase 1 — Board
- [x] Toggle, `trackerView` pref, columns, cards, drag and keyboard moves.
### Phase 2 — Polish & tests
- [x] CSS for all themes and narrow widths; es/fr/de strings.
- [x] `e2e/kanban-board.spec.js`: columns and markers, drag, keyboard move, activity-log entry, filters and remembered choice, table still works.

## API / schema changes
None. No migration.

## Acceptance criteria
- [x] A Table / Board toggle in the Tracker header; the choice survives a reload (prefs).
- [x] One column per stage with counts; cards show company, title, next-step date, overdue marker and a link to open the application.
- [x] A card moves by drag and by keyboard (Shift + arrows, Move to…); each move writes the same `Saved → Applied` style log entry as the table.
- [x] Archived scope, search and stage chips apply to the board; narrow windows scroll sideways.
- [x] Reduced motion removes the card animation; no new dependency.

## Risks & notes
- Native HTML5 drag-and-drop does not work on touch screens; the Move to… menu is the touch path.
- A failed move (validation, backend error) leaves the card where it was and says why.
