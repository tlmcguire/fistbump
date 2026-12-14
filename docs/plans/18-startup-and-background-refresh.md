# 18. Start at login

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Planned (background refresh shipped)
**Depends on:** [14](14-saved-search-auto-refresh.md) — the `run_on_launch` setting this feature pairs with.

## Goal
Fistbump starts itself at login and keeps saved searches warm, so the user opens the app (or clicks a notification) to find results already waiting. All local; the user opts in explicitly.

## Shipped since this plan was written (verified v0.9.2)
- Silent background refresh: the saved-search scheduler runs due searches on its own (v0.8.0), and scheduled checks keep running while the app sits in the tray (`keepSearchesRunning`, `src-tauri/src/desktop.rs`).

## Scope
In:
- `tauri-plugin-autostart` registered in the Tauri host with a Settings toggle ("Start when I log in").
- `automation.run_on_launch` (item 14): due saved searches run once when the app starts.
- The single-instance plugin is already registered; starting at login must not open a second window.

Out:
- The scheduler and tray background behavior (shipped).
- Notification delivery of results (item 15).

## Phases & tasks
### Phase 1 — Autostart
- [ ] Add `tauri-plugin-autostart`; Settings toggle wired through `ipc_call`; platform registration (Launch Agents on macOS, startup entry on Windows) handled and labeled.
- [ ] Verify login starts one instance and the window opens without duplicating a running one.

### Phase 2 — Run on launch
- [ ] Scheduler runs `run_on_launch` searches once at startup, honoring each search's interval.

### Phase 3 — Tests
- [ ] E2E: the toggle persists; launch runs due searches once.

## Acceptance criteria
- [ ] With autostart on, Fistbump appears at login without a second instance.
- [ ] On launch, due saved searches run once without user action.
- [ ] `go test ./...`, `npm test` pass.

## Risks & notes
- Autostart registration differs per OS; test each platform's behavior before shipping the toggle as default-on (it ships default-off).