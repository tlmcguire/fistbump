# Wave 5 — Fill-in (progress tracker)

**Wave:** 5 · **Branch:** `feat/wave5-fill-in` · **Status:** In progress

**Goal:** fill in the remaining gaps from [wave-overview.md](wave-overview.md) as capacity allows: item 24 makes cross-search duplicates visible ("seen in 2 other searches"), item 25 opens a company view from any result, item 31 diffs any two saved resume versions, item 32 adds native Anthropic and Gemini providers, item 38 adds a full JSON export with a round-trip import, and item 39 wires meaningful events into local scripts through webhook hooks.

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 24 — Cross-search dedupe awareness | [24-cross-search-dedupe.md](24-cross-search-dedupe.md) | S | 14 (shipped, Wave 1) | Done |
| 2 | 25 — Company view | [25-company-view.md](25-company-view.md) | M | nothing | Done |
| 3 | 31 — Resume version-to-version diff | [31-resume-version-diff.md](31-resume-version-diff.md) | S | nothing | Done |
| 4 | 32 — Native Anthropic & Gemini providers | [32-anthropic-gemini-providers.md](32-anthropic-gemini-providers.md) | M | nothing | Done |
| 5 | 38 — Full JSON export | [38-json-export.md](38-json-export.md) | S | nothing | Done |
| 6 | 39 — Webhook / script hooks | [39-webhook-hooks.md](39-webhook-hooks.md) | S | 14 (shipped, Wave 1) | Done |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

## Progress detail

### 1. Item 24 — Cross-search dedupe awareness

- [x] **Phase 1 — Backend:** `search_seen` migration (`036_search_seen.sql`, cascade delete, posting_key index); upsert on every scheduled or on-demand run in `scheduledSearch`; enrichment of live search results, a saved search's latest result (excluding its own sightings) and saved jobs with `seen_in_searches`, `seen_in_search_names`, `first_seen_at`; orphan sweep wired into storage cleanup.
- [x] **Phase 2 — Renderer:** "Seen in N searches" chip on search results and saved jobs, naming the searches and the first-spotted date (tooltip), and the same chip in the schedule dialog and Home's changed-listings digest. The "new only" requirement ships as the existing "New or updated since last check" control (item 14's pinned-search mechanism), which already hides postings seen in earlier runs of the pinned search — documented in the plan.
- [x] **Phase 3 — Docs & tests:** api.md (route fields + semantics paragraph), schema.md (`search_seen` table), user guide; store tests (upsert stamps, grouping, exclusion, cascade, sweep, 10k-row lookup in 14 ms), api tests (cross-search enrichment on schedule + live + jobs), e2e `cross-search-dedupe.spec.js` (schedule chip from Home's dialog, Find-view chip).

### 2. Item 25 — Company view

- [x] **Phase 1 — Backend:** `GET /v1/companies/{name}/overview` — history grouping (saved jobs + applications by exact case-insensitive name, trashed out, archived kept), known boards from the public catalog + watchlist + the user's own saved-job boards, site and sources, `possible_matches` for near names; tests.
- [x] **Phase 2 — Renderer:** company drawer (slide-over dialog, Esc closes) with identity (logo tile, site link, sources), open roles (delegates to the existing search pipeline with the company set, so fit/rating/rate-limit states are the app's own), known boards, and the user's history with stages; entry points on search results, saved jobs (card and row) and tracker rows.
- [x] **Phase 3 — Docs & tests:** api.md Companies section; user guide; e2e `company-drawer.spec.js` (drawer open + history block, honest empty state, tracker and result entry points).

### 3. Item 31 — Resume version-to-version diff

- [x] **Phase 1 — Backend:** `GET /v1/resumes/{id}/diff?compare={other_id}` using the existing diff package; 422 on missing/self/cross-profile compare, 404 on unknown ids; unit tests (identical all-unchanged, reordered sections, word changes with del/add detail).
- [x] **Phase 2 — Renderer:** "Compare" button per saved version in Master Resume; read-only compare dialog with a version picker and the Tailor's word-level diff rendering (del/ins marks, unchanged-sections toggle, honest no-changes state); the dialog states that unsaved editor state is not compared. The provenance-link sub-item is documented as a deviation in the plan: the library shows no base-version provenance and tailored resumes keep their own base-vs-result diff in the Tailor.
- [x] **Phase 3 — Docs & tests:** api.md route row; user guide; e2e `resume-version-diff.spec.js` (word-level comparison and the no-changes state).

### 4. Item 32 — Native Anthropic & Gemini providers

- [x] **Phase 1 — Abstraction:** `ai.remote.provider` setting (openai default, anthropic, gemini) validated in both the AI route and the settings route; `Remote` carries the provider and dispatches per provider; the OpenAI path is unchanged behind it.
- [x] **Phase 2 — Anthropic adapter:** Messages API client (`base_url` + `/messages`), system messages lifted to the top-level `system` field, text-block parsing, `x-api-key` + `anthropic-version` headers, fixture tests, key redaction.
- [x] **Phase 3 — Gemini adapter:** generateContent client (`base_url` + `/models/{model}:generateContent`), `systemInstruction`, assistant→`model` role mapping, parts parsing, `x-goog-api-key` header, fixture tests. Both providers report `ErrUnavailable` for embeddings (no such endpoint), so semantic search stays local.
- [x] **Phase 4 — UI & docs:** settings provider picker with per-provider hints and auto-filled addresses; api.md (route + settings rows), user guide; e2e `ai-providers.spec.js` exercises both providers end to end against mock loopback endpoints.

### 5. Item 38 — Full JSON export

- [x] **Phase 1 — Backend:** `GET /v1/export/full` — versioned document (`schema_version: 1`) with 13 user tables in dependency order plus settings, secret names filtered, 512 MB cap pointing at the ZIP backup; `POST /v1/import/full` with required `dry_run`, PRAGMA-driven row validation (missing NOT NULL columns, unknown columns), id-conflict skipping, and one-transaction atomic commit. Settings keep the table's storage shape so re-import is byte-identical.
- [x] **Phase 2 — Renderer:** Settings "Full JSON export & import" — **Export all (JSON)** downloads the document; **Import JSON…** reads a file, shows the dry-run preview (rows ready, conflicts, invalid rows) in a confirm dialog, then commits and reports imported/skipped counts.
- [x] **Phase 3 — Docs & tests:** api.md export section + route summary row; schema.md version note; user guide; Go round-trip test (export A → import fresh B → spot-check) plus dry-run/invalid/conflict/rejection tests; e2e `full-export.spec.js` for the UI path (fresh-DB round-trip lives in Go tests — the harness runs one backend per worker; deviation recorded in the plan).

### 6. Item 39 — Webhook / script hooks

- [x] **Phase 1 — Backend:** settings keys (`automation.webhook_url`, `automation.webhook_events`, `automation.webhook_allow_remote`, `automation.webhook_last_error`); bus dispatcher on a 16-slot queue — fire-and-forget, 5 s timeout, one retry, quiet failure logging; loopback-only by default with explicit remote acknowledgement (settings validation and dispatcher both enforce it); five-event whitelist with publishers for `saved-search-run`, `application-status`, `revision-done`, `model-download-done` (`follow-up-due` reserved); `POST /v1/automation/webhook/test` synchronous probe.
- [x] **Phase 2 — Renderer:** Automations view webhook section — URL field, per-event checkboxes, remote acknowledgement, **Send test hook** button, last-error line (deviation: Automations view, not Settings — recorded in the plan).
- [x] **Phase 3 — Docs & tests:** api.md automation-hooks section with payload example and event table; six Go tests (validation, dispatch shape + no leak, retry-once + logging, selection filter, remote acknowledgement, test route); e2e webhook.spec.js (real stage change → hook delivery over the bus, UI controls, remote refusal).

## Completion checklist

- [x] All six items Done; acceptance criteria of each plan pass. (24: 6561808 + 5017697; 25: d589b0d; 31: 86e4aac; 32: bd6fccd; 38: 6094f6a; 39: 7fbf9d7 — each plan's acceptance criteria met, deviations recorded in the plans.)
- [x] `go test ./...`, `npm test`, `cargo test --lib`, and e2e green on the branch. (go 24 packages ok, npm 89/89, cargo --lib 18 passed, e2e 114 passed — after item 39.)
- [x] `docs/api.md`, `docs/schema.md` (item 24 adds a table), user guide updated. (api.md: seen-in/search-profile sections from items 24–32, export/import section, automation-hooks section; schema.md: `search_seen` table and the export document version note; user guide: company view, resume diff, provider picker, full export/import, webhook hooks.)
- [x] `docs/planned-features.md` fill-in references updated; `docs/plans/wave-overview.md` status noted.

## Progress log

- 2026-12-15 — Item 24 done: cross-search dedupe awareness. `search_seen` records every run's posting keys; search results, a saved search's latest result and saved jobs say "seen in N searches" and name them; the schedule view excludes its own sightings; delete cascades and cleanup sweeps orphans. Tests: 4 store funcs incl. a 10k-row lookup in 14 ms, 2 api funcs, e2e cross-search-dedupe.spec.js (2). go 24 pkgs, npm 89/89.
- 2026-12-15 — Item 25 done: company view. `GET /v1/companies/{name}/overview` assembles local history, known boards and identity; the drawer slide-over opens from results, saved jobs and tracker rows, and its open-roles button delegates to the existing search pipeline. Tests: 3 api funcs, e2e company-drawer.spec.js (4). go 24 pkgs, npm 89/89, cargo --lib 18.
- 2026-12-15 — Item 31 done: resume version-to-version diff. `GET /v1/resumes/{id}/diff?compare=` reuses the diff package; the Master Resume version list gains a Compare dialog with the Tailor's word-level rendering. Tests: TestResumeVersionDiff, e2e resume-version-diff.spec.js. go 24 pkgs, npm 89/89, cargo --lib 18.
- 2026-12-15 — Item 32 done: native Anthropic & Gemini providers. `ai.remote.provider` setting; the remote client speaks the Messages and generateContent APIs natively (key in headers, redacted errors, no embeddings — semantic search stays local). Settings gains a provider picker with per-provider hints. Tests: seven unit tests plus e2e ai-providers.spec.js against mock endpoints. go 24 pkgs, npm 89/89, cargo --lib 18.
- 2026-12-15 — Item 38 done: full JSON export & import. `GET /v1/export/full` (schema_version 1, dependency order, secrets filtered) and `POST /v1/import/full` (dry-run preview, atomic commit, conflict skipping); Settings gains Export all / Import JSON… with a dry-run confirm dialog. Tests: three Go tests incl. a fresh-database round-trip, e2e full-export.spec.js. go 24 pkgs, npm 89/89, cargo --lib 18.

- 2026-12-15 — Item 39 done: webhook / script hooks. The bus dispatcher POSTs {event, at, data} (ids only) to a configured local webhook, loopback-only by default, one retry, quiet failure logging; Automations view gains the webhook section with test button and last-error line. Tests: six Go tests, e2e webhook.spec.js. go 24 pkgs, npm 89/89, cargo --lib 18.
