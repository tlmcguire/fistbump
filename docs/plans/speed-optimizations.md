# Speed & Startup Optimizations

**Wave:** 2 companion (performance track) · **Branch:** `perf/startup-speed` · **Status:** Complete (verified 2026-12-13)
Pairs with the feature roadmap in [planned-features.md](../planned-features.md); this file tracks the startup/app-speed workstream so nothing is forgotten. Items marked **[x]** are verified done; **[ ]** items remain.

## Goal
The app should feel instant: the window appears immediately, the UI paints from local state while the backend warms up, and boot work that does not block the first interaction happens in the background. Data stays local; no behavior is lost.

## Measured baseline (2026-06-12, this machine, release build)
| Stage | Time | Evidence |
|---|---|---|
| Go backend → `PORT=` on empty DB | 0.03–0.15 s | timed `bin/darwin-arm64/fistbump-core` 3× |
| Go backend → `PORT=` on real 16 MB DB | 0.16 s warm / 0.50 s cold | timed against a copy of the real database |
| Window visibility | blocked until backend start **plus** keychain restore | `src-tauri/src/lib.rs` `setup()` used `block_on` before `create_main_window` |
| Renderer boot assets | ~650 KB parsed/evaluated | 59 KB HTML + 156 KB blocking CSS + 430 KB in 23 `defer` scripts, all views eager |
| Home mount | ~6 API calls + mascot PNGs (up to 396 KB) | `home.js` `refresh()` + `pipeline()` |

**Conclusion:** the backend is fast; the latency was structural (window gated on backend + keychain) and the renderer parsed every view's code at boot.

## Already done before this workstream (verified, no action needed)
- [x] SQLite pragmas: `synchronous(NORMAL)`, `cache_size(-16000)`, `temp_store(MEMORY)`, WAL, `busy_timeout(5000)` — `backend/internal/db/db.go` `dsn()`.
- [x] Go build flags: `-trimpath` + `-ldflags "-s -w"` — `scripts/build-go.js` `LDFLAGS`.
- [x] PDF.js (2.2 MB) loaded lazily via dynamic import — `app/renderer/js/pdf-preview.js`.
- [x] llama-server and model weights fully lazy — `backend/internal/ai/local.go` starts on demand.
- [x] `font-display: swap` on both webfonts — `styles/finish.css`.
- [x] No update check or other network call at boot (Settings button only) — verified across renderer.

## Scope
In:
1. **Window-first boot** (Tauri host): create the main window before the backend starts; backend starts in the background; emit `backend:ready`; keep the error-screen behavior on failure (close the main window so only the error screen remains).
2. **Keychain off the critical path**: `restore_remote_key` runs after backend start, not before the window.
3. **Early `PORT=`** (Go backend): bind and announce the listener before startup maintenance; move job cleanup, cache purges, and the legacy-cache removal into a background goroutine; consolidate the duplicate settings reads.
4. **Lazy view scripts** (renderer): load `job-parser`, `resume-builder`, `diff-view`, `tracker`, `settings`, `worddiff`, `pdf-preview` on first use instead of at boot; shared `el`/`fill` helpers move to an eager `js/dom.js`; cross-view entry points (`Tracker.open`, `Tailor.open`, `JobParser.openListing/runSearch/openJob`, `ResumeBuilder.reveal`) route through `window.App.ensure(name)`.
5. **Backend-ready refresh**: renderer listens for `backend:ready` and refreshes Home so data fills in when the backend lands.
6. **Startup timing marks**: Go logs milestones to stderr; the host logs window/backend timings — so the next round is measured, not guessed.
7. **Tracking file**: this document, updated as items land.
Out (documented, deliberately not done):
- WebP/AVIF mascot compression — no image tooling on the build machine (`cwebp`, Pillow, ffmpeg all absent); needs a tool decision first.
- Deferring `themes.css` / `views.css` — render-blocking but visually load-bearing; theme flash risk outweighs the ~60 KB gain. `motion.css` deferral also skipped for the same first-paint-consistency reason; revisit with real paint measurements.
- Streaming AI output — tracked as feature item 30 in the roadmap, not a boot optimization.
- Home aggregate endpoint (`GET /v1/home`) — valuable but a feature change; Home already parallelizes its calls and now refills on `backend:ready`. Revisit if the first paint still feels slow with real data.

## Phases & tasks

### Phase 1 — Boot sequence (host + backend)
- [x] Rewrite `src-tauri/src/lib.rs` `setup()`: window created immediately; backend start moved to `async_runtime::spawn`; `restore_remote_key` after start; `backend:ready` event emitted; startup failure closes the main window and shows the error screen as before.
- [x] Add `onBackendReady` to `app/renderer/js/tauri-bridge.js` (`listen('backend:ready')`).
- [x] Reorder `backend/cmd/fistbump-core/main.go`: listener bind + `PORT=` before maintenance; maintenance goroutine (job cleanup, cache/logo purges, legacy `RemoveAll`, hourly ticker); single settings read reused for remote config and cleanup.
- [x] Timing marks: Go `slog` milestones (db open, listening, maintenance done); host `eprintln` (window shown ms, backend ready ms).

### Phase 2 — Renderer lazy loading
- [x] Create `app/renderer/js/dom.js` exposing `window.DomHelpers = {el, fill}` (definitions moved verbatim from `resume-builder.js`).
- [x] `resume-builder.js` takes `el`/`fill` from `DomHelpers`, still re-exports them.
- [x] `home.js` and `tracker.js` take `el`/`fill` from `DomHelpers`.
- [x] `app.js`: `VIEW_SCRIPTS` map, `loadScript`, async `show()` returning a readiness promise, `window.App.ensure(name)`, `window.App.ensureSettings()` (loads `settings.js`, mounts once); remove the eager `window.Settings.mount()`.
- [x] `openJobsTab` re-passes the tab click after the jobs view is ready (preserves first-mount behavior).
- [x] `job-parser.js`: `selectTab("settings")` triggers `window.App.ensureSettings()`; `Tracker.open` / `Tailor.open` call sites route through `App.ensure`.
- [x] `home.js` and `tracker.js`: cross-view `open`/`reveal` call sites route through `App.ensure`.
- [x] `index.html`: remove the seven lazy `<script>` tags; add `js/dom.js` before `js/home.js`.
- [x] Update `app/tests/dom-helpers.test.js` to load `dom.js` then `resume-builder.js`.

### Phase 3 — Backend-ready fill-in
- [x] `home.js`: listen for backend-ready and `refreshIfVisible()` so Home fills in when the backend lands.

### Phase 4 — Verification
- [x] `cd backend && go test ./...`
- [x] `npm test` (renderer + script tests)
- [x] `npm run test:rust` (cargo test)
- [x] `npm run build:go` + re-time backend startup on an empty and a real-size DB (PORT must arrive before maintenance completes)
- [x] `npm run test:e2e` (Chromium smoke: views navigate, no console errors, lazy scripts load)
- [x] Debug host build launched with `FISTBUMP_USER_DATA` pointed at a temp dir: window-shown timing precedes backend-ready in stderr; app killed after verification
- [x] Update this file with results

## Re-landed on 0.9.1 (rebase re-verification)
The branch was rebased onto `origin/main` (0.9.1) and re-verified there; the 0.9.1 suites are larger than the ones the results above came from.

| Check | Result |
|---|---|
| `cd backend && go test ./...` | all packages pass |
| `cargo test` | 14/14 pass |
| `npm test` | 85/85 pass |
| `npm run test:e2e` | 77/77 pass |
| Backend → `PORT=`, 17 MB DB copy | 15 ms (database open 8 ms); maintenance strictly after the port |

Two fixes landed with the rebase:
- `src-tauri/src/backend.rs`: with the window opening before the backend, the first API calls can arrive while it is still starting; `call()` now waits up to 20 s for startup instead of failing with a "not running" notice on every launch.
- `app/renderer/js/app.js`: Settings mounts at idle via `ensureSettings({refresh: false})`, or on first open, whichever comes first — the update dot and the post-restart refresh work, and the first open does not double-refresh.

## Acceptance criteria
- [x] The window appears without waiting for the backend or the keychain (host timing logs prove ordering).
- [x] `PORT=` is printed before job cleanup and cache purges run (Go timing logs prove ordering); maintenance still happens exactly once per launch.
- [x] First paint parses only the eager scripts; opening Jobs/Resume/Tailor/Tracker/Settings loads their code on demand with no console errors (e2e proves it).
- [x] Home shows its shell immediately and fills in when `backend:ready` fires; a backend that fails to start still shows the error screen and nothing else.
- [x] All existing test suites pass; `el`/`fill` behavior is unchanged (dom-helpers tests).
- [x] Startup is measurably faster or the same everywhere; no regression in any timed stage.

## Risks & notes
- Lazy loading changes boot ordering: every cross-view call must route through `App.ensure`; value-returning cross-view calls (`ResumeBuilder.skillMatch` from job-parser) are satisfied by listing `resume-builder.js` in the jobs view's script dependencies instead of stubbing.
- The settings update dot appears when Settings mounts — at idle or on first open, whichever comes first (it mounts via `ensureSettings`); the auto-check does not exist at boot anyway.
- Debug-host verification opens a real window on the user's machine; it is killed immediately and uses a temp data dir, never the real database.
- If future boot work needs measurement, the timing marks in Phase 1 are the source of truth.

## Results (verified 2026-12-13, this machine)

| Check | Result |
|---|---|
| `cd backend && go test ./...` | all packages pass |
| `npm test` | 37/37 pass (incl. dom-helpers with the new `dom.js`) |
| `npm run test:rust` (`cargo test`) | 9/9 pass |
| `npm run test:e2e` (Playwright, real backend) | 13/13 pass |
| `npm run build:go` | darwin-arm64 + darwin-x64 built |
| Backend → `PORT=`, empty DB | 18–65 ms (3 runs; best 18.4 ms), was 30–150 ms |
| Backend → `PORT=`, real 16 MB DB | 18–22 ms (3 runs), was 160 ms warm / 500 ms cold |
| Ordering proof (timestamped streams) | `startup: database open ms=10` → `PORT=` at 191.2 ms wall → `startup: listening ms=14` → `startup: maintenance done ms=3` — maintenance runs strictly after the port is announced |
| App launch (debug build, `FISTBUMP_USER_DATA` temp dir) | `window shown in 687 ms`, `backend ready in 1122 ms` — the window appears ~435 ms before the backend, and Home fills in on `backend:ready`; app killed after capture |

### Fixes found while verifying
- **`backend/internal/api/drafts.go` did not compile at HEAD** (committed in 586fa4c with lowercase `apiError{status:…}` fields against the pointer-receiver `apiError`, `models.Draft` instead of `models.ApplicationDraft`, and `*string` Summary passed to `strings.TrimSpace`). Fixed minimally to the established patterns (`unavailable()` helper, pointer literals, nil-checked deref) so the backend builds and the test suites run. Not a speed change. **Superseded after the rebase:** the fix commit was dropped when the branch was re-landed on 0.9.1 — 0.9.1 already contains the equivalent fix, verified by `go build`, `go vet` and the full test suites.
- **Settings first open was empty under lazy loading**: the Jobs view calls `window.Settings?.refresh()` when the Settings tab is picked, but with lazy loading that ran before `settings.js` finished loading, so the optional chain skipped it and nothing retried. `App.ensureSettings()` now calls `Settings.refresh()` right after the first mount; the e2e storage spec caught it and passes.
