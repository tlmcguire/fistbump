# 14. Saved-search auto-refresh — SSE event bus

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Done (Wave 1, branch `feat/wave1-automation-core`; scheduler shipped)
**Depends on:** nothing. The scheduler this pushes from is already in the app; the bus is the remaining shared foundation for items 15, 16, 17, 26 and 30 — build it first.

## Goal
The renderer learns about scheduled search runs the moment they happen, without polling: an SSE event bus that publishes run results to every open view, so badges and indicators stay fresh by push.

## Shipped since this plan was written (verified v0.9.2)
- Backend scheduler: interval runs per saved search (`backend/internal/store/saved_search_schedule.go` — `interval_hours`, `next_run_at`, `last_run_at`, pause via `search.schedules_paused`), schedule CRUD, manual run, and history routes (`GET/PUT /v1/saved-searches/{id}/schedule`, `POST .../schedule/run`, `GET .../schedule/history`).
- Run history in `saved_search_runs`: `new_count`, `changed_count`, `partial`, `shortlisted_count`, errors, with retention pruning.
- Scheduler shipped in v0.8.0; the schedule UI, "N new / M updated" indicators and the Home change feed landed with it (`app/renderer/views/job-parser/search-checks.js`, `views/home/home.js`).
- Background checks while the app sits in the tray (`keepSearchesRunning`, `src-tauri/src/desktop.rs`).

## Scope
In:
- An SSE event bus: `GET /v1/events/stream` (the existing `/v1/events` CRUD routes are calendar/app events and stay), loopback token auth, a hub of per-connection channels, non-blocking drop for slow clients, and a startup `state` event so reconnecting renderers resync.
- Emit `saved-search-run` events `{id, name, new_count, changed_count}` when a scheduled run finishes.
- One shared `EventSource` in `tauri-bridge.js`, re-dispatched as `fistbump:events` CustomEvents.
- Renderer: the "N new since …" pill driven by run events instead of fetch-on-open; an `automation.run_on_launch` setting so due searches also run once when the app starts.

Out:
- The scheduler, runs table, schedule UI and tray behavior (shipped).
- OS notifications (item 15 consumes this bus).
- Auto-tailor (16) and auto-save rules (17) build on the bus but are separate plans.

## Design
- The bus is a hub of subscriber channels; each SSE connection registers one. Events are not persisted — on reconnect the renderer re-fetches saved searches to recover state.
- A scheduled run publishes its result as it finishes; the loop itself is unchanged.
- `run_on_launch` reuses the existing due-selection logic: searches whose `last_run_at` is older than their interval run once at startup.

## Phases & tasks
### Phase 1 — Event bus
- [x] SSE route with loopback token auth; hub with `Publish(event, data)`, per-connection channels, drop for slow clients.
- [x] Emit `saved-search-run` on run completion; emit `state` on connect so a renderer resyncs.

### Phase 2 — Renderer wiring
- [x] Shared `EventSource` in `tauri-bridge.js` → `fistbump:events` CustomEvents.
- [x] Run-driven "N new" pill; `run_on_launch` setting honored by the scheduler.

### Phase 3 — Tests and docs
- [x] E2E: start the backend with a fake searcher, wait a tick, assert the run is recorded and the SSE event is delivered.
- [x] Update `docs/api.md` (route, setting key).

## API / schema changes
- `GET /v1/events/stream` (SSE). No schema change.
- Settings: `automation.run_on_launch`.

## Acceptance criteria
- [x] With a scheduled search due, the renderer updates its New badge from the event without polling or reopening the view.
- [x] A reconnecting renderer receives the startup `state` event and resyncs.
- [x] With `run_on_launch` on, due searches run once at startup without user action.
- [x] `go test ./...`, `npm test` pass; e2e covers the tick path.

## Risks & notes
- The backend exits when stdin closes; the bus must share that context and shut down cleanly.
- Events are not persisted; reconnect resyncs by re-fetching state.
## Build notes (Wave 1)

- The renderer never opens the SSE stream itself: `EventSource` cannot carry the
  bearer header, and the renderer holds neither the backend URL nor the token by
  design. The Tauri host (`src-tauri/src/backend.rs`) keeps one stream open per
  backend generation and re-broadcasts each frame as a `backend:event` IPC event;
  the shared listener in `tauri-bridge.js` re-dispatches it as `fistbump:events`.
  The plan's "shared EventSource" is this pump — same contract, one hop fewer to
  leak the token.
- Flushing SSE needed `http.NewResponseController`: the logging middleware's
  writer wrapper does not promote `Flush()` because it is not part of
  `http.ResponseWriter`'s method set.
- `run_on_launch` drains every due search once at launch, capped at 20 per launch.
