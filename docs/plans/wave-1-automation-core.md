# Wave 1 — Automation core (progress tracker)

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Branch:** `feat/wave1-automation-core` · **Status:** Done

**Goal:** the freshness loop goes hands-off. The saved-search scheduler already runs in the background; Wave 1 gives it a push channel (SSE bus), a control room (Automations page), OS-level telling (new-match and download notifications), silent intake (auto-save rules), hands-off startup (start at login + run on launch), and bulk preparation (auto-tailor queue). Every feature keeps the human decision: nothing is ever auto-accepted, tracked, or exported.

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 14 — SSE event bus | [14-saved-search-auto-refresh.md](14-saved-search-auto-refresh.md) | S | nothing (foundation) | Done |
| 2 | 40 — Automations page shell | [40-automations-page.md](40-automations-page.md) | M | none hard; 14 makes it live | Done |
| 3 | 15 — New-match + download notifications | [15-os-notifications.md](15-os-notifications.md) | S | 14 | Done |
| 4 | 17 — Auto-save rules | [17-auto-save-rules.md](17-auto-save-rules.md) | S | 14 | Done |
| 5 | 18 — Start at login | [18-startup-and-background-refresh.md](18-startup-and-background-refresh.md) | S | pairs with 14's `run_on_launch` | Done |
| 6 | 16 — Auto-tailor queue | [16-auto-tailor-queue.md](16-auto-tailor-queue.md) | M | 14; heaviest bus-consumer | Done |

### Parallel quick wins (anytime, zero dependencies — slot between items above)

| Item | Plan | Effort | Why now | Status |
|------|------|--------|---------|--------|
| 26 — History UI & trends | [26-search-run-history.md](26-search-run-history.md) | S | backend already shipped; visible value now, and it seeds the personal-demand story 41/42 build on | Done |
| 28 — Tailor keyboard loop | [28-tailor-keyboard-loop.md](28-tailor-keyboard-loop.md) | S | top-rated UX gap from the app's own critique | Done |
| 20 — Multi-location search | [20-multi-location-search.md](20-multi-location-search.md) | S | cheap query upgrade | Done |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

## Progress detail

### 1. Item 14 — SSE event bus

- [x] **Phase 1 — Event bus:** `GET /v1/events/stream` with loopback token auth; hub with `Publish(event, data)`, per-connection channels, non-blocking drop for slow clients; emit `saved-search-run` on run completion and `state` on connect.
- [x] **Phase 2 — Renderer wiring:** shared `EventSource` in `tauri-bridge.js` re-dispatched as `fistbump:events`; run-driven "N new" pill; `automation.run_on_launch` setting honored by the scheduler.
- [x] **Phase 3 — Tests and docs:** e2e (fake searcher → tick → run recorded + SSE event delivered); `docs/api.md` updated (route, setting key).

### 2. Item 40 — Automations page shell

- [x] **Phase 1 — Shell + scheduled searches:** `#/automations` route, nav item, palette command, lazy script entry; scheduled-searches section reusing `search-checks.js`; Find and Home cards link to the page.
- [x] **Phase 2 — Placeholders + notifications:** rules and auto-tailor placeholder cards; notification toggles inline (follow-ups due at minimum).
- [x] **Phase 3 — Fold-ins and live updates:** item 17 rules section replaces placeholder (done); item 16 queue section replaces placeholder (done); item 14 SSE wiring removes polling. (Phase 3 fold-ins are tracked under items 16/17.)

### 3. Item 15 — New-match + download notifications

- [x] **Phase 1 — Kinds:** `new-matches` subscribed to `saved-search-run`, deduped per search per run; `download-finished` on model-download completion.
- [x] **Phase 2 — Settings & tests:** enable toggles + test button in Settings; permission request on first enable; e2e for trigger and dedupe.

### 4. Item 17 — Auto-save rules

- [x] **Phase 1 — Backend:** `saved_searches.rules_json` column + store functions; scheduler hook saves qualifying new postings (deduped, capped); `saved_search_runs.saved_count`.
- [x] **Phase 2 — Renderer:** rule editor on each saved search; "Saved automatically" badge + filter chip.
- [x] **Phase 3 — Tests and docs:** unit tests for rule gating and dedupe; e2e (2 new postings, 1 above threshold → exactly 1 badged save); api.md, schema.md.

### 5. Item 18 — Start at login

- [x] **Phase 1 — Autostart:** `tauri-plugin-autostart` + Settings toggle ("Start when I log in"), default-off; verify one instance at login.
- [x] **Phase 2 — Run on launch:** scheduler runs due searches once at startup (shares item 14's `run_on_launch` wiring).
- [x] **Phase 3 — Tests:** toggle persists; launch runs due searches once.

### 6. Item 16 — Auto-tailor queue

- [x] **Phase 1 — Backend:** `revisions.source` column (migration); `POST /v1/revisions/queue` with dedupe; scheduler hook enqueues tailoring for new jobs above `automation.auto_tailor_min_fit` when `automation.auto_tailor` is on (capped per run).
- [x] **Phase 2 — Renderer:** "Queue all new" control on Discover results and Saved jobs; queue tray with engine badges; settings (toggle, min-fit slider, engine picker).
- [x] **Phase 3 — Tests and docs:** unit (queue dedupe, source labeling, threshold gating); e2e (queue 3 jobs with rules engine → all done, suggestions pending); api.md, schema.md, user guide.

### 7. Item 26 — History UI & trends

- [x] **Phase 2 — Renderer:** history strip on saved-search rows (counts + status, error text for failed runs); weekly totals line on Home.
- [x] **Phase 3 — Docs:** api.md route note (already shipped and documented); user guide lands in the wave-completion pass.

### 8. Item 28 — Tailor keyboard loop

- [x] **Phase 1 — Keys & focus:** j/k/a/r/e key handler with focus-context guards; focus ring across themes.
- [x] **Phase 2 — Progress & help:** "N of M reviewed" counter; `?` shortcuts popover; Settings shortcut list.
- [x] **Phase 3 — Tests & docs:** unit (key guards, focus order); e2e (keyboard-only review); user guide lands in the wave-completion pass.

### 9. Item 20 — Multi-location search

- [x] **Phase 1 — Backend:** `Query.Locations` with validation/normalization; per-place grouping any-match + remote-inclusion + ranking bump; unit tests.
- [x] **Phase 2 — Renderer:** comma-separated location input parsed into `locations` (chips deferred); saved-search round-trip test.
- [x] **Phase 3 — Docs:** api.md Query shape; user guide lands in the wave-completion pass.

## Wave completion

- [x] All six core items Done; acceptance criteria of each plan pass.
- [x] All three quick wins (26, 28, 20) Done; acceptance criteria of each plan pass.
- [x] `go test ./...`, `npm test`, and e2e green on the branch.
- [x] `docs/api.md`, `docs/schema.md`, user guide updated for new routes, columns, and settings keys.
- [x] `docs/planned-features.md` Wave 2 table updated: shipped items dropped, numbers kept stable.

## Log

- 2026-12-14 — Branch `feat/wave1-automation-core` created off `main` (v0.9.2 docs state). Tracker doc added; item 14 started (exploration of server.go, scheduler, bridge done).
- 2026-12-14 — Item 14 done: SSE bus in the Go backend (token auth, hub, `state` + `saved-search-run` events, `run_on_launch` drain), Tauri host pump re-broadcasting frames as `backend:event`, shared renderer listener re-dispatching `fistbump:events`, Home and the schedule dialog refresh from events instead of polling. `go test ./...` (all packages), `cargo test --lib` (18), `npm test` (85) and the new `e2e/automation.spec.js` all pass. Fixed a pre-existing motion unit test that tripped on the `bar-top` class. Build notes are in the item 14 plan.
- 2026-12-14 — Wave scope widened: items 26 (history UI & trends), 28 (tailor keyboard loop) and 20 (multi-location search) added as parallel quick wins — zero dependencies, slot between the core items. Wave is now nine items.
- 2026-12-14 — Item 40 done: Automations page at `#/automations` (scheduled-search rows over the shipped API, pause-all + run-on-launch toggles, inline notification toggle, rules/queue placeholders), nav entry + palette command + shortcut 7, Find/Home links, event-bus refresh, e2e covering mount, controls and palette. `npm test` (85) and e2e green.
- 2026-12-14 — Item 15 done: new-match notifications on the bus (deduped per search per run by timestamp), download-finished on the Settings poller (deduped per download id), Settings toggles + test button + permission request on first enable, inline toggles on the Automations page, `app:notify-permission` IPC. e2e covers trigger, replay dedupe, zero-count silence and the test button; `npm test` (85) and `cargo test --lib` (18) green.
- 2026-12-14 — Item 17 done: `rules_json` on saved searches (migration 033, with `saved_search_runs.saved_count` and `jobs.saved_by_rule`), `PUT /v1/saved-searches/{id}/rules` with threshold validation, scheduler intake hook (fit + max-missing gate, connector dedupe, 20-per-run cap, runs before raw text is stripped). Renderer: rule editor + rules summary on the Automations page, "Saved automatically" badge and "Auto-saved" chip in the jobs list, "N saved automatically" in schedule history. `saved_by_rule` filter on `GET /v1/jobs`. Tests: two new Go unit tests, e2e test 3 stages two catalog postings via the agent routes and asserts exactly one badged save; `go test ./...`, `npm test` (85), `cargo test --lib` (18) and e2e green. api.md (Saved searches section, jobs param) and schema.md (033 columns) updated.
- 2026-12-14 — Item 18 done: `tauri-plugin-autostart` (LaunchAgent strategy) registered in the desktop builder; `app:autostart` / `app:autostart-set` IPC channels read and write the OS registration (state lives in the OS, not settings); "Start when I log in" toggle in Settings → Desktop and shortcuts, default off. One instance at login rides the existing single-instance plugin. E2E test 4 covers toggle persistence across restarts; the launch half is `TestRunOnLaunchRunsDueSearchesOnce` (item 14). `cargo test --lib` (18), `npm test` (85) and e2e green.
- 2026-12-14 — Item 16 done: `revisions.source` column (migration 034, default `manual`); `POST /v1/revisions/queue` (1–50 job ids, live-round dedupe, shared enqueue path with the scheduler hook); `automation.auto_tailor` / `auto_tailor_min_fit` / `auto_tailor_engine` settings; hook queues rule-intaked jobs above the threshold, capped at 10 per check, labeled `auto`, falling back to rules when no model is ready. Renderer: auto-tailor section on the Automations page (toggle, fit slider, engine picker, queue tray of recent auto rounds with Review links) and a "Queue tailoring" bulk action in the jobs list. Unit tests for dedupe, validation, gating and the cap; e2e test 5 queues three jobs and asserts done rounds with pending suggestions. `go test ./...`, `npm test` (85), `cargo test --lib` and e2e green. api.md and schema.md updated; user guide lands in the wave-completion pass.
- 2026-12-14 — Item 26 done: history UI over the shipped runs table — no backend work. Each scheduled-search row on the Automations page carries a "Run history" strip (Complete/Partial/Failed status with timestamp, counts line, failed runs name their error inline); Home's Search activity section sums the trailing seven days of the scheduled searches' stored run rows ("N new roles across M searches this week", singular forms handled, hidden when nothing ran). Deleting a search removes its history from the UI (rows rebuild from entries; runs cascade). E2E test 6 covers the strip, the totals line and the delete. `go test ./...`, `npm test` (85) and e2e (6) green. User guide lands in the wave-completion pass.
- 2026-12-14 — Item 28 done: the tailor review keyboard loop finished (a j/k/a/r/e handler had existed since phase 8). Decision logic extracted to a pure review-keys.js module (unit-testable guards, no bulk-accept action); Enter opens the edit, ? toggles a shortcuts popover; the focused card gets aria-current and real DOM focus (preventScroll) plus a 2px --accent-hover focus ring (the app's per-theme focus token); Cmd/Ctrl+Enter saves and Esc cancels the edit field; Settings gained the ? row. 4 unit tests and e2e/tailor-keys.spec.js (keyboard-only review, typed keys stay text in edits, states persist across reload). npm test (89), listing-flow + layout e2e (20) and the new spec green.
- 2026-12-14 — Item 20 done: multi-location search. `Query.Locations` sits beside `Location`; `SearchLocations()` folds, dedupes and splits comma-separated places (a two-letter part stays with the city before it, so `Columbia, SC` is one place). Validation caps at 8 places, each ≤ 60 chars. The real fix was per-place grouping in the greenhouse matcher (each place its own terms + state set; a posting passes on any one) — asking for `Columbia, SC` and `Boston` together no longer rejects `Boston, MA`. `LocationOK`/`LocationScore` take the groups and single-location matching is unchanged; a posting matching more than one place ranks 0.05 higher. `customPostingMatches` and feeds match any place; radius mode clears the locations. Renderer parses the location box into `locations` with the same rule; saved searches round-trip. Tests: locations_test, multi_location_test, saved_search_location_test, plus item 14's `TestEventHubDropsForSlowSubscriber` made deterministic (drain between publishes). `go test ./...` green (23 packages), `npm test` (89), listing-flow + smoke e2e (71) green. api.md Query shape updated.
- 2026-12-14 — Wave 1 complete. All six core items (14, 40, 15, 17, 18, 16) and all three quick wins (26, 28, 20) are Done with their plan acceptance criteria passing. Final suites on the branch: `go test ./...` green (23 packages, 0 fail), `npm test` 89/89, `cargo test --lib` 18 passed, and the full Playwright e2e suite 86 passed. Docs: api.md (Query shape, saved-search rules, revisions queue, autostart), schema.md (033/034 columns), and the user guide (Automations hub, auto-save rules, auto-tailor queue, notifications, start at login, multi-location search, the tailor key loop) are updated. planned-features.md drops the shipped items and keeps numbers stable, and a new wave-overview.md tracker sequences the work after Wave 1 (Waves 2-5 and 41 -> 42).
