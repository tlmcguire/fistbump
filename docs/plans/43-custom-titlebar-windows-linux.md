# 43. Custom titlebar & menu strip (Windows and Linux)

**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** M · **Status:** Shipped (item 43, PR #165, open)
**Wave:** 2 · **Phase:** H — UI/UX · **Effort:** M · **Status:** Shipped (item 43, feat/titlebar-verify) — verified by tests on macOS; Windows/Linux hardware check recorded in the PR
**Depends on:** nothing. macOS chrome stays untouched; this adds the missing menu strip on Windows and full chrome parity on Linux.

## Goal
One designed window chrome per platform: a custom HTML titlebar carrying a menu strip (File, Edit, View, Go, Window, Help) on Windows and Linux, while macOS keeps its system menu bar and repositioned traffic lights. The user should never see default OS chrome that doesn't match the app's design.

## Current state (verified against main, Wave 1)
- **macOS**: transparent window, `TitleBarStyle::Overlay`, `hidden_title`, traffic lights at (16,19), `Effect::Sidebar` vibrancy that follows window-active state (`lib.rs` macos cfg). Menus live in the system menu bar (`menus.rs`: Fistbump/File/Edit/View with accelerators ⌘, ⌘Q, ⌘N, ⌘⇧N, ⌘O, ⌘⇧E, ⌘F, ⌘=/⌘−).
- **Windows**: `decorations(false)` + Mica effect + brand background color; custom `.win-controls` (minimize/maximize/close) injected by `tauri-bridge.js`, win32 only; toolbar reserves 140px for them (`base.css:385`). **No menu strip** — the native menu bar has nowhere to render under frameless chrome, and accelerator behavior under frameless windows needs verification.
- **Linux**: only `background_color` is set (`lib.rs:161`); the window keeps default WM decorations and the WM/GTK menu bar — chrome that doesn't match the design.
- **Titlebar today**: an empty drag strip (`.titlebar.drag`, `index.html:20`) with `data-tauri-drag-region`.

## Scope
In:
- **One menu model, two renderers.** Refactor `menus.rs` into a platform-agnostic menu definition (id, label, accelerator, action, submenu) as the single source of truth. macOS keeps rendering it natively into the system menu bar; Windows and Linux render the same model as an HTML menu strip in the custom titlebar.
- **Menu strip (Win/Linux)** — File, Edit, View, Go, Window, Help as v3-styled dropdowns (paper panel, ink marks, theme tokens, High Contrast variant). Keyboard: Alt+letter opens a menu, arrows navigate, Enter activates, Escape closes; `role=menubar/menu/menuitem`, `aria-expanded`, focus management.
- **Menu content** (mirrors the macOS system menu bar):
  - **File** — New Search (⌘/Ctrl+N), Paste a Job Posting (⌘⇧N), Import Resume… (⌘O), Export Applications as CSV… (⌘⇧E), Settings… (⌘,), Quit (⌘Q)
  - **Edit** — Cut / Copy / Paste / Select All (via the existing clipboard plugin)
  - **View** — Bigger Text (⌘=/Ctrl+=), Smaller Text (⌘−), Fullscreen
  - **Go** — Home, Your Jobs, Tracker, Automations, Tailor, Library, Settings (route jumps; the macOS menu bar gains this menu too, for parity)
  - **Window** — Minimize (⌘M), Maximize/Zoom (label toggles), Close Window (⌘W)
  - **Help** — Documentation, Report an Issue, Check for Updates…, About Fistbump (native About on macOS; themed dialog on Win/Linux)
- **Window-controls parity** — extend the `.win-controls` injection to Linux; frameless Linux window (`decorations(false)`) matching Windows; toolbar padding per platform.
- **Titlebar double-click** toggles maximize on Win/Linux (pairs with the backlog's double-click conventions).
- **macOS unchanged** apart from the added Go menu: traffic lights, overlay drag strip, Sidebar vibrancy and system menu bar stay exactly as they are.
- **i18n** — every menu label through the existing de/fr/es locale files.

Out:
- macOS chrome changes (already native and on-design).
- Menu items for features that don't exist yet — the strip exposes shipped actions only.
- Linux tray/notification parity (separate if ever needed).

## Design
- The menu model lives in Rust (`menus.rs`) so accelerators and actions stay centralized; the renderer receives the serialized model and draws it. One definition, two renderers, no drift.
- Dropdowns are themed HTML rather than native popups: native popups can't be styled to the paper/ink design, and the HTML path is testable in the existing e2e harness.
- Frameless Linux needs WM care: verify drag-region move and control resize across common compositors; document a fallback (re-enable decorations) for misbehaving WMs.

## Phases & tasks
### Phase 1 — Menu model + Windows strip
- [x] Refactor `menus.rs` into the shared model; macOS rendering and accelerators keep working unchanged.
- [x] HTML menu strip on win32: six dropdowns with keyboard + aria behavior.
- [ ] Verify accelerators still fire under frameless Windows chrome; register shortcuts explicitly if Tauri drops any. (The renderer re-implements every accelerator with a 200 ms dedupe, so none should be lost; unverified on a real Windows window.)

### Phase 2 — Linux parity
- [x] Frameless Linux window; extend `.win-controls` + toolbar padding to linux.
- [x] Titlebar double-click maximize (Win/Linux): the bridge toggles maximize on a titlebar double-click; behavioral tests cover Windows, Linux and macOS silence.
- [ ] Drag-region behavior across common WMs (needs real hardware).

### Phase 3 — macOS parity + polish
- [x] Add the Go menu to the macOS system menu bar; About dialog on Win/Linux.
- [x] i18n for all labels; theme and High Contrast checks; strip height 28–32px so it reads as part of the canvas, not a browser toolbar.

## API / schema changes
- None backend-facing; the menu model is configuration sent to the renderer. No user-data changes.

## Acceptance criteria
- [ ] Windows and Linux show the custom titlebar with the six menus; every item performs its action and its accelerator fires.
- [x] macOS behavior is unchanged apart from the added Go menu.
- [x] Menus are fully keyboard-operable, screen-reader labeled, and localized in de/fr/es.
- [ ] The Linux window moves and resizes correctly under common compositors; min/max/close work.
- [x] `go test ./...`, `npm test` pass; e2e covers menu-model parity, dropdown keyboard behavior, and route jumps.

## Risks & notes
- Linux window-manager diversity is the main risk — frameless windows behave differently across compositors; test early, keep the decorations fallback documented.
- Frameless Windows accelerator behavior must be verified before assuming ⌘,/⌘Q work.
- Keep the strip slim and theme-aware; a heavy chrome bar would undo the frameless/Mica work already done.
