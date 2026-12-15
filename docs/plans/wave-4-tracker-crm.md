# Wave 4 — Tracker CRM (progress tracker)

**Wave:** 4 · **Phase:** I — Tracker & Applications · **Branch:** `feat/wave4-tracker-crm` · **Status:** Complete

**Goal:** turn the tracker from a list of current values into a record of the search. Item 34 gives every application an append-only activity log with a timeline in the tracker, item 37 builds response-rate analytics on top of it, item 35 adds follow-up and thank-you draft templates, and item 36 lets the tracker be filled from an existing spreadsheet via CSV import. Sequencing rationale lives in [wave-overview.md](wave-overview.md).

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 34 — Application activity log | [34-application-activity-log.md](34-application-activity-log.md) | M | nothing | Done |
| 2 | 37 — Response-rate analytics | [37-response-rate-analytics.md](37-response-rate-analytics.md) | S | 34 | Done |
| 3 | 35 — Follow-up & thank-you drafts | [35-follow-up-drafts.md](35-follow-up-drafts.md) | S | nothing | Done |
| 4 | 36 — Tracker CSV import | [36-tracker-csv-import.md](36-tracker-csv-import.md) | M | nothing | Done |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

## Progress detail

### 1. Item 34 — Application activity log

- [x] **Phase 1 — Backend:** migration `035_application_events.sql`; store append/list functions and the old-vs-new diff that turns an update into events; events written server-side in the same transaction as every mutation (create, update, archive, unarchive, bulk-status, bulk-archive); bulk writes tagged with one batch id; `GET /v1/applications/{id}/events`; api.md, schema.md.
- [x] **Phase 2 — Renderer:** expandable timeline row per application in the tracker (the table has no detail drawer); relative dates; kind icons; rapid same-kind edits within a minute collapse into one line with a count.
- [x] **Phase 3 — Tests & docs:** 6 store unit tests (event kinds, diffs, batch tagging, append-only); e2e `application-events.spec.js` (ordered timeline, bulk batch, tracker row); user guide updated.

### 2. Item 37 — Response-rate analytics

- [x] **Phase 1 — Backend:** `applications_timeline.go` — weekly buckets by the Monday of `date_applied` with sparse-week fill and a rolling four-week rate; role keyword buckets (engineer/designer/analyst/other, deterministic, documented); time-to-first-response from the activity log; time-in-stage averages with a date_applied fallback for logs-less applications. `GET /v1/applications/stats` gains `timeline`, `by_role`, `time_to_response`, `time_in_stage`; one new store pass (`AllApplicationEvents`). Unit tests with fixture dates including a sparse week.
- [x] **Phase 2 — Renderer:** inline SVG charts in the tracker stats card — weekly bars, response-rate line with dashed rolling average, role bars, first-response note — with `<title>` tooltips carrying exact numbers and a "View as table" fallback. Static SVG, so reduced-motion is honored by construction.
- [x] **Phase 3 — Docs & tests:** api.md stats route + keyword list; user guide; e2e `analytics.spec.js` (charts with seeded data, hidden without applied dates).

### 3. Item 35 — Follow-up & thank-you draft templates

- [x] **Phase 1 — Backend:** draft kinds `thank_you`, `follow_up`, `withdrawal` with tone control (brief/warm/formal) and default prompts; resume-grounded short-email templates; follow-up timing language only from the job's tracked application's real `date_applied` (new `GetApplicationForJob` lookup); 150-word cap validated after generation, never silently trimmed; AI tasks constrained the same way. Unit tests per kind plus the word-cap rejection.
- [x] **Phase 2 — Renderer:** Kit quick bar grows + Thank-you / + Follow-up / + Withdrawal buttons and a persistent Brief/Warm/Formal tone toggle; email cards get kind badges, a shorter editor, an `N/150 words` counter, and letter-length iterate chips filtered out.
- [x] **Phase 3 — Tests & docs:** e2e `follow-up-drafts.spec.js` (grounded thank-you, real follow-up timing, formal tone, withdrawal, copy, no invented timing without an application); api.md drafts routes + kind/tone/cap explanation; user guide Kit paragraph.

### 4. Item 36 — Tracker CSV import

- [x] **Phase 1 — Backend:** `POST /v1/applications/import` with CSV or JSON-row parsing (header-name tolerant, BOM stripped, semicolon separator detected), per-row validation (company/title required, dates checked, unknown status defaults to Saved with a warning), dedupe against existing jobs and earlier rows by listing URL or company+title+date, `dry_run` preview, and an all-or-nothing commit through `WithTx` that creates a `manual`-source job stub plus its application per row. New store pass `JobIdentities`. Unit tests: headers/BOM, bad dates, unknown status, duplicates, include_duplicates, oversize, missing identity column, JSON variant, 409 without a profile.
- [x] **Phase 2 — Renderer:** "Import CSV" in the tracker toolbar opens a preview panel: file pick, per-row state table (ready / duplicate / invalid with reasons and warnings), counts line, "import duplicates anyway" tick, and a summary message after commit.
- [x] **Phase 3 — Docs & tests:** api.md import route + semantics paragraph; user guide; e2e `csv-import.spec.js` (preview → commit → dedupe → import-anyway, and a Fistbump export re-imported into a second fresh core instance with matching rows).

## Wave completion

- [x] All four items Done; acceptance criteria of each plan pass.
- [x] `go test ./...` (24 packages), `npm test` (89), `cargo test --lib` (18) and e2e (102) green on the branch.
- [x] `docs/api.md` and user guide updated for the new routes and flows; `docs/schema.md` needed no change (no new tables).
- [x] `docs/planned-features.md` Phase I table updated: shipped items dropped, numbers kept stable.
- [x] `docs/plans/wave-overview.md` status noted (waves 3 and 4 marked shipped).

## Log
- 2026-12-14 — Branch `feat/wave4-tracker-crm` created off `origin/main`. Tracker added; item 34 started.
- 2026-12-14 — Item 34 done: application activity log. New `application_events` table (append-only, cascades with the application) with kinds `created`, `status`, `notes`, `resume_attached`, `pdf_exported`, `next_step`, `archived`, `restored`. Events are computed server-side from the old-vs-new row diff inside the store, so both UI and agent routes write them in the same transaction as the change; bulk operations write one event per application sharing a batch id. Detail formats: status `Old → New` single / `moved to X` bulk; notes text or `(cleared)`; resume `Base resume: <label>`; next-step date or `(cleared)`. `GET /v1/applications/{id}/events` returns them oldest first. IPC wired through routes.rs, tauri-bridge, api.js, and the e2e harness. Tracker gained a clock button per row opening an expandable timeline row: kind icons, human-readable details, relative dates, same-kind edits within a minute collapsed with a count pill, bulk events marked. Tests: 6 store unit tests, e2e application-events.spec.js (3). npm 89/89, cargo --lib 18, go build green. api.md (endpoint + event shape), schema.md (table + relationship + cascade), user guide, plan 34 updated.- 2026-12-14 — Item 37 done: response-rate analytics. `/v1/applications/stats` gains `timeline` (weekly buckets by the Monday of `date_applied`, sparse weeks zero-filled, rolling four-week response rate), `by_role` (deterministic keyword buckets, order documented in api.md), `time_to_response` (average days from applying to the first logged move into Interviewing/Offered; logs-less applications excluded, not guessed), and `time_in_stage` (from the activity log, date_applied fallback). Charts are static inline SVG in the tracker stats card: weekly bars, rate line + dashed rolling average, role bars, exact-number tooltips, and a table fallback; no animation, so reduced-motion holds. Tests: 7 unit tests (sparse weeks hand-computed, role determinism, time math) + endpoint test; e2e analytics.spec.js (2). go 24 packages green, npm 89/89, cargo --lib 18, e2e 98/98.
- 2026-12-14 — Item 35 done: follow-up & thank-you drafts. Draft kinds `thank_you`, `follow_up`, `withdrawal` join cover_letter/qa/interview_prep with tone control (brief/warm/formal, persisted), default prompts, and resume-grounded short-email templates. Follow-up timing comes only from the job's tracked application's real `date_applied` via a new `GetApplicationForJob` lookup; with no application no elapsed-time claim is made. Generated short emails over 150 words are rejected, not trimmed. Kit quick bar: three email buttons + tone toggle; email cards show kind badges, `N/150 words`, and hide letter-length iterate chips. Tests: 2 new Go tests (per-kind grounding/tone/timing/validation + word-cap 422), e2e follow-up-drafts.spec.js (2). npm 89/89, go api+store green.
- 2026-12-14 — Item 36 done: tracker CSV import. `POST /v1/applications/import` parses CSV or JSON rows header-tolerantly, validates (company/title required, real dates, unknown status defaults to Saved with a warning), dedupes by listing URL or company+title+date against existing and in-file rows, previews via `dry_run`, and commits good rows in one transaction; stub jobs are `manual`-source (documented deviation: the source CHECK cannot be safely extended). Tracker gained an Import CSV panel with a per-row preview table and an import-anyway tick. Tests: 3 new Go test funcs, e2e csv-import.spec.js (2, incl. export → fresh-DB re-import). go 24 pkgs, cargo --lib 18, npm 89/89, e2e 102/102.
