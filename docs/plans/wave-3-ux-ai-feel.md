# Wave 3 — UX & AI feel (progress tracker)

**Wave:** 3 · **Phase:** H — UI/UX · **Branch:** `feat/wave3-ux-ai-feel` · **Status:** Done — software complete; item 43 awaits a check on real Windows and Linux windows

**Goal:** make Fistbump feel fast, guided and at home on the desktop. The first-run wizard and hardware-aware model advice remove the blank-form cold start (29 + 33), streaming output makes the core loop feel faster (30), and the custom titlebar with a menu strip gives Windows and Linux designed window chrome while macOS keeps its system menu bar and gains the Go menu (43). The work was built on `docs/titlebar-plan-desktop-feel` and merged into this branch; item 31 (resume version diff) shipped alongside it.

Each item below links to its plan; task checkboxes mirror the plan's own checkboxes. Item plans carry the full scope, design and acceptance criteria — this doc is only the overview and progress record.

## Build order & status

| Order | Item | Plan | Effort | Depends on | Status |
|-------|------|------|--------|------------|--------|
| 1 | 29 — First-run setup wizard | [29-first-run-wizard.md](29-first-run-wizard.md) | M | nothing | Done |
| 2 | 33 — Hardware-aware model advice | [33-hardware-model-advice.md](33-hardware-model-advice.md) | S | nothing | Done |
| 3 | 30 — Streaming AI output | [30-streaming-ai.md](30-streaming-ai.md) | M | nothing | Done |
| 4 | 43 — Custom titlebar & menu strip | [43-custom-titlebar-windows-linux.md](43-custom-titlebar-windows-linux.md) | M | nothing | Built — software done; real-hardware check pending |

## Progress detail

### 1. Items 29 + 33 — First-run wizard and hardware-aware model advice

- [x] **Item 29 (54b3451):** the wizard walks a new user through meeting Pico, importing or pasting a resume, stating target positions and preferred mode, and running a first search. Skippable at every step; the `onboarded` preference marks it done; Settings and the command palette replay it. Renderer-only; `e2e/wizard.spec.js` covers the flow, keyboard operation and replay.
- [x] **Item 33 (4d263ef):** the backend reads machine memory (free memory on Windows and Linux; total only on macOS, so free-memory advice is off there) and marks the writing model that fits comfortably — `recommended`, `reason` and `reason_note` on `GET /v1/models`. Advice only; a chosen model is never replaced. `e2e/model-advice.spec.js` covers it.

### 2. Item 30 — Streaming AI output

- [x] **Phase 1 — Backend (3834041):** the model streams while it writes. `revision-progress` (`started`/`chunk`/`done`/`failed`) and `draft-progress` SSE events carry drafts as they form; `chunk` is a preview that has not passed the guard and is shown as a draft, never as a suggestion. The rules engine keeps sending only `started` and `done`.
- [x] **Phase 2 — Renderer:** streaming in the Tailor and draft flows with finer-grained stall timers; labels localized in de/fr/es; `e2e/streaming.spec.js` covers it.

### 3. Item 43 — Custom titlebar & menu strip

- [x] **Phase 1 — Menu model + Windows strip (bbb7ed4):** `menus.rs` refactored into one platform-agnostic menu model — File, Edit, View, Go, Window, Help — rendered natively on macOS and as an HTML menu strip on Windows and Linux, with keyboard and aria behavior and accelerators re-implemented in the renderer with dedupe. `cargo test --lib` covers the model; `e2e/menustrip.spec.js` the strip.
- [x] **Phase 2 — Linux parity (bbb7ed4, plus this branch):** frameless Linux window with a documented `FISTBUMP_LINUX_DECORATIONS=1` fallback; `.win-controls` extended to Linux; titlebar double-click maximizes or restores, covered by `app/tests/window-chrome.test.js` for Windows, Linux and macOS silence. Drag-region behavior across common WMs still needs real hardware.
- [x] **Phase 3 — macOS parity + polish:** the Go menu joins the macOS system menu bar; the About dialog on Windows and Linux; labels localized in de/fr/es; the strip stays slim and theme-aware.

## Wave completion

- [x] All items built; the software acceptance criteria of each plan pass. Item 43's remaining checks need real Windows and Linux windows.
- [x] `go test ./...`, `npm test`, `cargo test --lib`, and full e2e green on the branch. (24 Go packages, 0 failures; 94 renderer tests; 21 `cargo test --lib`; 121 e2e specs, all passing.)
- [x] `docs/api.md` up to date: the resume diff endpoint, the model recommendation fields and the streaming events landed with the work. No schema change: Wave 3 adds no tables or columns.
- [x] User guide updated: the first-run wizard, model recommendation and streaming output, and the frameless window chrome with titlebar double-click.
- [x] `docs/planned-features.md` Phase H noted: 29, 30, 31, 33 shipped in Wave 3; 43 built, awaits hardware check; 32 open.
- [x] `docs/plans/wave-overview.md` status noted: Wave 3 marked shipped, 43 awaits a hardware check.

## Log

- 2026-12-14 — Wave 3 work merged into `feat/wave3-ux-ai-feel` from `docs/titlebar-plan-desktop-feel`: items 29, 30, 33 and 43 plus the desktop-feel polish and item 31 (resume version diff).
- 2026-12-14 — Item 43 finished: titlebar double-click maximize on Windows and Linux, with behavioral tests for all three platforms.
- 2026-12-14 — Wave 3 closeout: this tracker, the wave overview, planned-features and the user guide updated; full verification green (go 24 packages, npm 94, cargo 21, e2e 121).
