# 40. Automations page

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** M · **Status:** Done (Wave 1, branch `feat/wave1-automation-core`)
**Depends on:** nothing hard — the saved-search schedule API is already shipped. Item 14 (SSE bus) makes it live; items 16 and 17 fold their sections in as they land.

## Goal
One page that owns everything that runs without the user: scheduled searches, auto-save rules, the auto-tailor queue, and notification preferences. Today the schedule UI is buried inside Find (`views/job-parser/search-checks.js`) and a feed on Home, and there is no home at all for rules or queues — an automations page gives the freshness loop a single, discoverable control room.

## Current state (verified v0.9.2)
- Schedule API shipped: `GET /v1/saved-search-schedules`, `GET/PUT /v1/saved-searches/{id}/schedule`, `POST .../schedule/run`, `GET .../schedule/history` (`backend/internal/api/server.go`).
- Schedule UI shipped but embedded: Find and Home open the same schedule card and latest result (`app/renderer/views/job-parser/search-checks.js`, `views/home/home.js`); pause via `search.schedules_paused`; tray keeps searches running (`src-tauri/src/desktop.rs`).
- Notifications: follow-up-due toggle + native notify exist (`app/renderer/js/desktop.js`, `src-tauri/src/desktop.rs`); new-match and download-finished kinds are item 15.
- Auto-save rules (item 17) and the auto-tailor queue (item 16) have no backend yet.
- The `feat/automations-page` branch was investigation-only (no diff against main); this plan is its successor.

## Scope
In:
- A new view `views/automations/automations.js` at route `#/automations`, registered in `app/renderer/js/app.js` with a lazy script entry (same pattern as the other views), plus a nav item and palette command.
- **Scheduled searches section**: every pinned search as a row — query summary, interval, next/last run, last result ("N new / M updated"), pause/resume, run-now. Reuse the `search-checks.js` pieces rather than duplicating them; Find and Home keep their cards and link here for management.
- **Rules section**: placeholder card until item 17's backend lands, then the rules list with enable/disable and "last fired" info.
- **Auto-tailor section**: placeholder card until item 16 lands, then the queue (pending drafts, threshold, bulk review link into Library).
- **Notifications section**: the existing toggles (follow-ups due, plus item 15's new-match and download-finished when they land) inline, instead of only in Settings.
- Run history link per search (item 26's UI when it lands; until then, the latest result line).

Out:
- The scheduler itself, schedule API, tray behavior (shipped).
- Auto-save rule logic (item 17) and auto-tailor logic (item 16) — this page hosts them, it does not build them.
- Live push updates (item 14): the page refreshes on mount and on user action without the bus; SSE only removes the polling.

## Design
- The page is a mount-time aggregator: it fetches schedules, rules (empty until 17), queue (empty until 16), and notification prefs, and renders four sections. Each section is a standalone component so 16/17 can drop theirs in without touching the page shell.
- Route-first: `#/automations` in the router table, lazy script like `views/tracker/tracker.js`; the nav entry sits next to Tracker since both are "work management" surfaces.
- When item 14's bus exists, a shared `EventSource` re-renders the scheduled-searches section on `saved-search-run` events instead of re-fetching on focus.

## Phases & tasks
### Phase 1 — Shell + scheduled searches
- [x] Route, nav item, palette command ("Automations"), lazy script entry in `app.js`.
- [x] Scheduled-searches section reusing `search-checks.js` components; pause/resume/run-now wired to the shipped API.
- [x] Find and Home cards gain a "Manage in Automations" link.

### Phase 2 — Placeholders + notifications
- [x] Rules and auto-tailor placeholder cards ("Ships with auto-save rules / auto-tailor queue").
- [x] Notification toggles inline (follow-ups today; 15's kinds appear when shipped).

### Phase 3 — Fold-ins and live updates
- [ ] Item 17 rules section replaces its placeholder when the backend lands.
- [ ] Item 16 queue section replaces its placeholder when the backend lands.
- [x] Item 14 SSE wiring removes polling.

## API / schema changes
- None. The page is read/write over shipped endpoints only (`/v1/saved-search-schedules`, `/v1/saved-searches/{id}/schedule`, pause setting). Items 17/16 add their own endpoints later.

## Acceptance criteria
- [x] `#/automations` opens from nav and palette; every pinned search is listed with interval, next run, last result, and pause/run controls that work against the shipped API.
- [x] Rules and auto-tailor placeholders render and explain what will appear there.
- [x] Notification toggles work inline (follow-ups due at minimum).
- [x] Find and Home still work unchanged and link to the page.
- [x] `npm test` and e2e cover route mount, schedule controls, and the placeholders.

## Risks & notes
- Keep the page read-mostly: it must not become a second scheduler or duplicate search logic — it hosts what already exists.
- If 16/17 slip, the page still ships with the scheduled-searches and notifications sections; placeholders make the roadmap visible inside the product.
## Build notes (Wave 1)

- The page follows the Tracker/Tailor navigation pattern: the nav button lives in the
  hidden section-switches strip (the router marks it, view code and shortcuts click it),
  with a palette command, the 7 keyboard shortcut, and "Manage in Automations" links from
  the Find schedule dialog and the Home activity section as the discoverable paths.
- Scheduled-search rows reuse `SearchChecks.summary` and the shipped schedule API; the
  pause control is the global `search.schedules_paused` setting ("Pause all scheduled
  checks") because pause ships globally, not per search.
- Run events refresh the rows from the bus (item 14); without the bus the page refreshes
  on mount and on user action.
- Rules and auto-tailor sections are placeholder cards; items 17 and 16 replace them when
  their backends land (tracked under those items).
