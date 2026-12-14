# 18. Start at login

**Wave:** 2 · **Phase:** E — Automation & Freshness · **Effort:** S · **Status:** Done (background refresh shipped)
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
- [x] Add `tauri-plugin-autostart`; Settings toggle wired through `ipc_call`; platform registration (Launch Agents on macOS, startup entry on Windows) handled and labeled.
- [x] Verify login starts one instance and the window opens without duplicating a running one.

### Phase 2 — Run on launch
- [x] Scheduler runs `run_on_launch` searches once at startup, honoring each search's interval.

### Phase 3 — Tests
- [x] E2E: the toggle persists; launch runs due searches once.

## Acceptance criteria
- [x] With autostart on, Fistbump appears at login without a second instance.
- [x] On launch, due saved searches run once without user action.
- [x] `go test ./...`, `npm test` pass.

## Build notes (Wave 1)
- `tauri-plugin-autostart = "2"` registered in the desktop builder with `MacosLauncher::LaunchAgent` (the plist strategy); the plugin's published v2 needs Rust 1.90, so the project's 1.93.1 toolchain builds it unchanged.
- Two IPC channels in `commands.rs`: `app:autostart` reads the registration back from the OS (`autolaunch().is_enabled()`), `app:autostart-set` enables or disables it. State is never stored in settings — the OS is the source of truth, so the toggle always shows what the system says.
- Settings → Desktop and shortcuts carries the "Start when I log in" toggle (`pref-autostart`), disabled until its state loads, default off, with an inline error line.
- One instance at login: the single-instance plugin (already registered) focuses the existing window when a second launch arrives, so a login launch alongside a running app cannot duplicate the window. Actual OS login cannot be exercised from e2e; the toggle-persistence e2e covers the renderer half, and `TestRunOnLaunchRunsDueSearchesOnce` (backend, item 14) covers the launch half.
- e2e test 4 in `e2e/automation.spec.js`: toggle on → restart → still on; toggle off → restart → still off (the harness keeps the registration in localStorage, standing in for the OS entry).

## Risks & notes
- Autostart registration differs per OS; test each platform's behavior before shipping the toggle as default-on (it ships default-off).