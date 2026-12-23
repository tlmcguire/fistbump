# 77. Calendar invite (.ics) import

**Wave:** unsequenced ("Platform & power users" backlog) · **Phase:** — · **Effort:** M · **Status:** Built on branch `feat/ics-import`
**Depends on:** nothing hard. Builds on the shipped `.ics` export (`GET /v1/applications/{id}/ics`), the calendar `events` table and API, the application activity log (item 34) and the CSV import's preview-then-confirm pattern (item 36).

## Goal
Interview invites arrive as `.ics` attachments. Drop one on the window and review what it holds: each event gets a guessed company and role and the best matching application, and the person decides per row — add it to an existing application, create a new job and application, or skip. Nothing is saved until they confirm. Deterministic parsing on local data; no network or model call.

## Current state (verified 2026-12-20)
- Export only: `appExportICS` writes a follow-up invite for an application's `next_step_date`. `views/calendar/ics.js` opens `.ics` files for the Rust-side calendar feeds, which are unrelated to the tracker.
- `events` (migration 008) holds interviews, calls and follow-ups with an optional `job_id`; it has no external-id column.
- `application_events` is append-only and free-form in `kind`.
- File-drop routing lives in `app/renderer/js/desktop.js` (`.eml` → alert import, resumes, posting text); the drop veil names what a drop will do from the dragged MIME type.

## Scope
In:
- A small Go package, `backend/internal/ics`, parsing VEVENT: `SUMMARY`, `DTSTART`, `DTEND`, `LOCATION`, `DESCRIPTION`, `ORGANIZER`, `URL`, `UID`, `STATUS`. Line folding, escaped text, all-day dates, UTC, floating and `TZID` times; caps of 1 MiB and 200 events.
- `POST /v1/calendar/import/preview` and `/apply` in `backend/internal/api/calendar_import.go`.
- A review dialog (`views/calendar/ics-import.js`), a `.ics` branch in the drop routing and veil, and an "Import calendar invite" button in the Tracker toolbar.
Out:
- Subscribing to a calendar feed (the Rust calendar feeds already read busy time).
- Recurrence (`RRULE`): the first occurrence imports; a warning is not raised because an interview invite is a single event.
- A new table or column. The UID lives in the event's notes.

## Design
- **Guessing.** Company: "Interview with X", "Role at X", "X – Role", a `Company:` line in the description, the organizer's email domain, then the event URL's host. Zoom, Meet, Teams, Webex, scheduling-tool and ATS hosts, free-mail domains, and summaries that are only meeting words never count. Role: the other half of "Role at X" / "X – Role", a `Role:` line, or "for the … role". Everything is a suggestion in editable fields.
- **Matching.** Existing applications ranked by normalized company (exact, then containment), live before archived and later stages first; up to five candidates.
- **Apply.** One transaction, validated first. Per event: find the existing calendar event by its `[ics-uid: …]` marker in notes and update it, or create it; log a `calendar` entry; move `next_step_date` to the invite's day when it is upcoming and the current one is empty, past or later. `create` makes a `manual` job stub and an `Interviewing` application. A cancelled invite removes an already imported event and skips a new one.
- **Stateless.** Preview and apply both receive the file text; apply re-parses it, so the client cannot invent event fields.
- **Time.** All-day events span their local days; a timed event with no end lasts an hour; floating and unknown-zone times read as the computer's local zone and the row says so; a span over 7 days is clamped to the events table's limit.

## Phases & tasks
### Phase 1: Backend
- [x] `ics` parser with tests, including malformed input and the size and event caps.
- [x] Preview and apply endpoints with tests: guessing table, match, create, re-import, cancel, validation, no-profile conflict.
### Phase 2: Renderer
- [x] Review dialog, drop routing and veil, Tracker button, activity label, es/fr/de strings.
### Phase 3: Docs & tests
- [x] `docs/api.md`, this plan, the backlog note, an e2e spec.

## API / schema changes
Two routes (see `docs/api.md`) and a new `calendar` activity kind. IPC: `events:previewIcs` and `events:applyIcs` in `tauri-bridge.js`, `api.js`, `routes.rs` and `e2e/harness.js`. No migration.

## Acceptance criteria
- [x] Dropping a `.ics` opens a review dialog; nothing is written until the person confirms each row.
- [x] Zoom/Meet/Teams links are never guessed as the company.
- [x] Each event can be matched to an existing application, created as a new one, or skipped.
- [x] An imported event appears on the calendar and the application's activity log, and sets the next step date when it is sooner.
- [x] Re-importing the same UID updates the event and never duplicates it.
- [x] Malformed, oversize and over-count files fail with a clear message and write nothing.
