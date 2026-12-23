# 85. Application journey timeline

**Wave:** unsequenced (Brainstorm round 3 backlog) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/application-journey`
**Depends on:** the activity log ([34](34-application-activity-log.md), shipped). Does not depend on interview reflections (PR #109) or follow-up cadence (PR #108), which edit the same detail view.

## Goal
One application's story at a glance: saved → applied → interview → offer (or rejection) on a horizontal timeline, with the dates and the gap between steps ("12 days waiting"), plus an export for career services or self-review. Deterministic arithmetic over rows the person already has; no model call, no migration, nothing leaves the machine.

## Current state (verified 2026-12-20)
- `application_events` (item 34) stores `created`, `status`, `notes`, `resume_attached`, `pdf_exported`, `next_step`, `archived`, `restored` events with server timestamps; `GET /v1/applications/{id}/events` lists them.
- `buildTimeInStage` and `buildTimeToResponse` (`backend/internal/api/applications_timeline.go`) aggregate across applications; nothing builds one application's ordered story.
- The Tracker's clock button opens an expandable history row under the application (`timelineRow`), which lists the raw events.
- Emails and drafts are not logged anywhere, so the journey cannot show them; this plan does not add logging.

## Scope
In:
- `GET /v1/applications/{id}/journey` (`backend/internal/api/applications_journey.go`).
- Inline-SVG horizontal timeline in the Tracker history row (`app/renderer/js/journey.js`), with a "View as list" fallback that is also the vertical stack on narrow windows.
- Export: Copy as text, Download Markdown, Download CSV, built in the renderer from the response.
Out:
- New event kinds, emails or drafts as steps, any migration.
- Printing to PDF (the Markdown/CSV files and copied text cover career-services hand-offs; PDF can follow if asked).
- Cross-application views (item 37's charts already cover aggregates).

## Design
- Steps: Saved (the application's `created_at`, pinned first), then status moves, the applied date, notes, next-step dates, resume attaches, PDF exports, archives and restores in time order. The first arrival into a stage is a stage step; later moves are `status` steps ("Moved back to Applied" when the stage rank drops).
- The person's own `date_applied` wins over the click that recorded it, and the step says when it was recorded. An applied date with no logged move (an import) still becomes a step. An Applied status with no date adds a warning instead of a guessed date.
- `gap_days` is whole UTC calendar days between consecutive steps, never negative; a step dated before the save keeps its date with a zero gap. Unreadable event stamps are skipped and named in `warnings`.
- Totals: days in all, days to first response (same definition as item 37), days in each stage (open stage to now or to the archive time; Rejected never counts), days waiting since the last step.
- Drawing: stage nodes are filled circles, other steps small hollow dots; gap labels sit on the rail; an open dashed segment carries "N days waiting". Colors are theme tokens only; nothing animates, so reduced motion holds by construction. The SVG scrolls horizontally inside a focusable region; at 720px and narrower the list replaces it as a vertical stack.
- Accessibility: the SVG is `role="img"` with a label pointing at the list; the list is a real `<ol>`; status messages for copy/download use `role="status"`; node tooltips use the app's `data-tip` tooltip.
- Export strings are built in the person's language through `I18n.t`; CSV cells that start with a formula character get a leading apostrophe (as in the Tracker CSV export). Their own notes are exported as written.

## Phases & tasks
### Phase 1 — Backend
- [x] `buildJourney` + endpoint; tests for ordering, gaps and totals (hand-computed), missing dates, out-of-order and backdated steps, a rejected application, and the HTTP route (including 404).
### Phase 2 — Renderer
- [x] `journey.js` (SVG timeline, list view, exports); hook in the Tracker history row; styles in `v3.css`; es/fr/de strings.
### Phase 3 — Docs & tests
- [x] `docs/api.md`; e2e `application-journey.spec.js`; channel edits (`tauri-bridge.js`, `api.js`, `routes.rs`, `e2e/harness.js` including its method list).

## API / schema changes
- New route `GET /v1/applications/{id}/journey`. No schema change.

## Acceptance criteria
- [x] Each step shows its date and the days since the previous step; an open wait shows "N days waiting".
- [x] Totals match hand-computed fixture numbers; a rejected application ends on its rejection and Rejected accrues no time.
- [x] The timeline works with the keyboard and screen readers through the list view; it is theme-safe and static.
- [x] Copy as text, Markdown and CSV contain only the application's own data and are generated locally.
- [x] `go test ./...`, `npm test`, `cargo check` and the Playwright suite pass.

## Risks & notes
- Gaps are calendar days in UTC, so a step logged late in a local evening can read a day off from the person's wall clock; the tooltip and list show the UTC day, matching the gap math.
- Applications created before item 34 have no log: they show Saved plus whatever dates the row still holds, with warnings, never invented steps.

## Merge notes
- Migrations used: none.
- Shared files edited: `app/renderer/views/tracker/tracker.js` (one line in `timelineRow` adding the journey card above the event list), `app/renderer/index.html` (one script tag), `app/renderer/styles/v3.css` (appended block after the history styles), `app/renderer/js/{api,tauri-bridge}.js`, `src-tauri/src/routes.rs`, `e2e/harness.js`, `backend/internal/api/server.go` (one route), `docs/api.md`, `docs/planned-features.md` (backlog note only), and the es/fr/de locale files (appended block).
- Depends on no open PR. PRs #108 and #109 add to the same detail view; the journey card is independent of them and the merge is a textual neighbor conflict at most.
