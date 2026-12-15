# Wave 4 — Tracker CRM (progress tracker)

**Wave:** 4 · **Phase:** I — Tracker & Applications · **Branch:** `feat/wave4-tracker-crm` · **Status:** In progress

**Goal:** turn the tracker from a list of current values into a record of the search. Item 34 gives every application an append-only activity log with a timeline in the tracker, item 37 builds response-rate analytics on top of it, item 35 adds follow-up and thank-you draft templates, and item 36 lets the tracker be filled from an existing spreadsheet via CSV import. Sequencing rationale lives in [wave-overview.md](wave-overview.md).

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 34 — Application activity log | [34-application-activity-log.md](34-application-activity-log.md) | M | nothing | Done |
| 2 | 37 — Response-rate analytics | [37-response-rate-analytics.md](37-response-rate-analytics.md) | S | 34 | Planned |
| 3 | 35 — Follow-up & thank-you drafts | [35-follow-up-drafts.md](35-follow-up-drafts.md) | S | nothing | Planned |
| 4 | 36 — Tracker CSV import | [36-tracker-csv-import.md](36-tracker-csv-import.md) | M | nothing | Planned |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

## Progress detail

### 1. Item 34 — Application activity log

- [x] **Phase 1 — Backend:** migration `035_application_events.sql`; store append/list functions and the old-vs-new diff that turns an update into events; events written server-side in the same transaction as every mutation (create, update, archive, unarchive, bulk-status, bulk-archive); bulk writes tagged with one batch id; `GET /v1/applications/{id}/events`; api.md, schema.md.
- [x] **Phase 2 — Renderer:** expandable timeline row per application in the tracker (the table has no detail drawer); relative dates; kind icons; rapid same-kind edits within a minute collapse into one line with a count.
- [x] **Phase 3 — Tests & docs:** 6 store unit tests (event kinds, diffs, batch tagging, append-only); e2e `application-events.spec.js` (ordered timeline, bulk batch, tracker row); user guide updated.

### 2. Item 37 — Response-rate analytics

- [ ] Per the plan.

### 3. Item 35 — Follow-up & thank-you draft templates

- [ ] Per the plan.

### 4. Item 36 — Tracker CSV import

- [ ] Per the plan.

## Wave completion

- [ ] All four items Done; acceptance criteria of each plan pass.
- [ ] `go test ./...`, `npm test`, `cargo test --lib`, and e2e green on the branch.
- [ ] `docs/api.md`, `docs/schema.md`, user guide updated for new routes, tables, and flows.
- [ ] `docs/planned-features.md` Phase I table updated: shipped items dropped, numbers kept stable.
- [ ] `docs/plans/wave-overview.md` status noted.

## Log
- 2026-12-14 — Branch `feat/wave4-tracker-crm` created off `origin/main`. Tracker added; item 34 started.
- 2026-12-14 — Item 34 done: application activity log. New `application_events` table (append-only, cascades with the application) with kinds `created`, `status`, `notes`, `resume_attached`, `pdf_exported`, `next_step`, `archived`, `restored`. Events are computed server-side from the old-vs-new row diff inside the store, so both UI and agent routes write them in the same transaction as the change; bulk operations write one event per application sharing a batch id. Detail formats: status `Old → New` single / `moved to X` bulk; notes text or `(cleared)`; resume `Base resume: <label>`; next-step date or `(cleared)`. `GET /v1/applications/{id}/events` returns them oldest first. IPC wired through routes.rs, tauri-bridge, api.js, and the e2e harness. Tracker gained a clock button per row opening an expandable timeline row: kind icons, human-readable details, relative dates, same-kind edits within a minute collapsed with a count pill, bulk events marked. Tests: 6 store unit tests, e2e application-events.spec.js (3). npm 89/89, cargo --lib 18, go build green. api.md (endpoint + event shape), schema.md (table + relationship + cascade), user guide, plan 34 updated.