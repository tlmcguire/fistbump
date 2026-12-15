# 34. Application activity log

**Wave:** 2 · **Phase:** I — Tracker & Applications · **Effort:** M · **Status:** Done (Wave 4, branch `feat/wave4-tracker-crm`)
**Depends on:** nothing. Adds a table beside `applications`; the tracker UI grows a timeline.

## Goal
Every application keeps a timestamped story: when it was created, when the stage changed, when notes were added, which resume was attached. The tracker becomes a real record of the search instead of a list of current values.

## Current state (verified 2026-12-13)
- `applications` holds current state only: `status`, `date_applied`, `next_step_date`, `notes` (single free-text field), `base_resume_id`, `tailored_resume_id`, timestamps (`backend/internal/models/models.go`).
- Bulk status changes exist (`POST /v1/applications/bulk-status`); no history of what changed when.
- The tracker has notes editing but no timeline view.

## Scope
In:
- `application_events` table: `(id, application_id, kind, detail, created_at)` with kinds `created`, `status`, `notes`, `resume_attached`, `pdf_exported`, `next_step`, `archived`, `restored`.
- Write events from every mutation route (single and bulk) in one transaction with the change.
- `GET /v1/applications/{id}/events`; tracker drawer shows a timeline with human-readable lines ("Stage: Applied → Interviewing · 3 days ago").
- Notes get structured entries: adding a note appends an event; the notes field remains for the latest free text.
Out:
- Contacts/interactions CRM beyond events (later idea).
- Editing or deleting history (the log is append-only; correction = new event).

## Design
- Events are written server-side only (never client-reported), so the log cannot drift from actual changes.
- Bulk operations write one event per affected application, tagged with the bulk batch id for grouping ("bulk: moved to Applied (5 applications)").
- Timeline rendering groups same-kind events within a minute (rapid edits collapse).

## Phases & tasks

### Phase 1 — Backend
- [x] Migration + store functions (append, list by application).
- [x] Wire events into create/update/bulk-status/archive/resume-attach/export routes.
- [x] `GET /v1/applications/{id}/events`; api.md, schema.md.

### Phase 2 — Renderer
- [x] Timeline component in the tracker; relative dates; kind icons. (Shipped as an expandable row under each application — the tracker table has no detail drawer.)
- [x] Notes editor shows "add note" as an event-append action.

### Phase 3 — Tests & docs
- [x] Unit: every mutation writes exactly the right event; bulk tagging.
- [x] E2E: change stage twice, add note → timeline shows both in order.

## API / schema changes
- New table `application_events` (migration; schema.md).
- `GET /v1/applications/{id}/events`.

## Acceptance criteria
- [x] Every status change, note, resume attach, export and archive writes an event with server time.
- [x] Bulk changes produce per-application events grouped by batch.
- [x] The timeline renders in order with human-readable lines and relative dates.
- [x] Events are append-only; no route deletes or edits them.
- [x] `go test ./...` and e2e pass.

## Risks & notes
- Keep event writes in the same transaction as the change so history can never miss an update.
- Volume is tiny (dozens per application); no retention work needed, but include the table in backup/restore and JSON export (item 38).