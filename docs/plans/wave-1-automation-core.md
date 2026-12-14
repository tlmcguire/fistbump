# Wave 1 — Automation core (progress tracker)

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Branch:** `feat/wave1-automation-core` · **Status:** In progress

**Goal:** the freshness loop goes hands-off. The saved-search scheduler already runs in the background; Wave 1 gives it a push channel (SSE bus), a control room (Automations page), OS-level telling (new-match and download notifications), silent intake (auto-save rules), hands-off startup (start at login + run on launch), and bulk preparation (auto-tailor queue). Every feature keeps the human decision: nothing is ever auto-accepted, tracked, or exported.

Each item below links to its plan; task checkboxes here mirror the plan's own checkboxes, and both are ticked together as work lands. Item plans carry the full scope, design, and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 14 — SSE event bus | [14-saved-search-auto-refresh.md](14-saved-search-auto-refresh.md) | S | nothing (foundation) | In progress |
| 2 | 40 — Automations page shell | [40-automations-page.md](40-automations-page.md) | M | none hard; 14 makes it live | Planned |
| 3 | 15 — New-match + download notifications | [15-os-notifications.md](15-os-notifications.md) | S | 14 | Planned |
| 4 | 17 — Auto-save rules | [17-auto-save-rules.md](17-auto-save-rules.md) | S | 14 | Planned |
| 5 | 18 — Start at login | [18-startup-and-background-refresh.md](18-startup-and-background-refresh.md) | S | pairs with 14's `run_on_launch` | Planned |
| 6 | 16 — Auto-tailor queue | [16-auto-tailor-queue.md](16-auto-tailor-queue.md) | M | 14; heaviest bus-consumer | Planned |

Status values: Planned → In progress → Done. An item is Done when its plan's acceptance criteria all pass and `go test ./...`, `npm test`, and e2e are green.

## Progress detail

### 1. Item 14 — SSE event bus

- [ ] **Phase 1 — Event bus:** `GET /v1/events/stream` with loopback token auth; hub with `Publish(event, data)`, per-connection channels, non-blocking drop for slow clients; emit `saved-search-run` on run completion and `state` on connect.
- [ ] **Phase 2 — Renderer wiring:** shared `EventSource` in `tauri-bridge.js` re-dispatched as `fistbump:events`; run-driven "N new" pill; `automation.run_on_launch` setting honored by the scheduler.
- [ ] **Phase 3 — Tests and docs:** e2e (fake searcher → tick → run recorded + SSE event delivered); `docs/api.md` updated (route, setting key).

### 2. Item 40 — Automations page shell

- [ ] **Phase 1 — Shell + scheduled searches:** `#/automations` route, nav item, palette command, lazy script entry; scheduled-searches section reusing `search-checks.js`; Find and Home cards link to the page.
- [ ] **Phase 2 — Placeholders + notifications:** rules and auto-tailor placeholder cards; notification toggles inline (follow-ups due at minimum).
- [ ] **Phase 3 — Fold-ins and live updates:** item 17 rules section replaces placeholder; item 16 queue section replaces placeholder; item 14 SSE wiring removes polling. (Phase 3 fold-ins are tracked under items 16/17.)

### 3. Item 15 — New-match + download notifications

- [ ] **Phase 1 — Kinds:** `new-matches` subscribed to `saved-search-run`, deduped per search per run; `download-finished` on model-download completion.
- [ ] **Phase 2 — Settings & tests:** enable toggles + test button in Settings; permission request on first enable; e2e for trigger and dedupe.

### 4. Item 17 — Auto-save rules

- [ ] **Phase 1 — Backend:** `saved_searches.rules_json` column + store functions; scheduler hook saves qualifying new postings (deduped, capped); `saved_search_runs.saved_count`.
- [ ] **Phase 2 — Renderer:** rule editor on each saved search; "Saved automatically" badge + filter chip.
- [ ] **Phase 3 — Tests and docs:** unit tests for rule gating and dedupe; e2e (2 new postings, 1 above threshold → exactly 1 badged save); api.md, schema.md.

### 5. Item 18 — Start at login

- [ ] **Phase 1 — Autostart:** `tauri-plugin-autostart` + Settings toggle ("Start when I log in"), default-off; verify one instance at login.
- [ ] **Phase 2 — Run on launch:** scheduler runs due searches once at startup (shares item 14's `run_on_launch` wiring).
- [ ] **Phase 3 — Tests:** toggle persists; launch runs due searches once.

### 6. Item 16 — Auto-tailor queue

- [ ] **Phase 1 — Backend:** `revisions.source` column (migration); `POST /v1/revisions/queue` with dedupe; scheduler hook enqueues tailoring for new jobs above `automation.auto_tailor_min_fit` when `automation.auto_tailor` is on (capped per run).
- [ ] **Phase 2 — Renderer:** "Queue all new" control on Discover results and Saved jobs; queue tray with engine badges; settings (toggle, min-fit slider, engine picker).
- [ ] **Phase 3 — Tests and docs:** unit (queue dedupe, source labeling, threshold gating); e2e (queue 3 jobs with rules engine → all done, suggestions pending); api.md, schema.md, user guide.

## Wave completion

- [ ] All six items Done; acceptance criteria of each plan pass.
- [ ] `go test ./...`, `npm test`, and e2e green on the branch.
- [ ] `docs/api.md`, `docs/schema.md`, user guide updated for new routes, columns, and settings keys.
- [ ] `docs/planned-features.md` Wave 2 table updated: shipped items dropped, numbers kept stable.

## Log

- 2026-12-14 — Branch `feat/wave1-automation-core` created off `main` (v0.9.2 docs state). Tracker doc added; item 14 started (exploration of server.go, scheduler, bridge done).