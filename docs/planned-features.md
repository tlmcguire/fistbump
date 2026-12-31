# Planned Features Roadmap
This document plans the next wave of Fistbump improvements, aligned with [PRODUCT.md](../PRODUCT.md): **local-first by default**, **human-approved AI edits**, **fast deterministic analysis**, and **zero cloud lock-in**.
Semantic search shipped in v0.9.1 as an opt-in embedding layer on top of the deterministic funnel, never a replacement.

Current release: v0.11.0. Every numbered item — 1–134 across Waves 1–7 — has shipped, so this document now carries only what is not shipped yet. The shipped record lives in the item plan files under `plans/` (each marked Shipped with its PR number) and in [release-notes.md](release-notes.md). Items 44–64 (Wave 6) never had individual plan files — their scope and acceptance criteria lived in the wave-6 roadmap, since removed as spent — and the wave planning files (wave-overview and wave-1–7) are gone too; git history is the archive for both.

Every new `window.api` channel also needs entries in `e2e/harness.js`. The next migration is 059.

Nothing numbered is queued. Promoting an idea below gives it the next item number (135+), a `plans/NN-slug.md` plan file, and its place in this document. All ideas are subject to the same positioning: local-first, deterministic-first, opt-in AI, no listing scraping. ★ = top pick by impact/effort.

## Open verification items

Not features, but the only work still outstanding on shipped items:
- **Item 43 hardware check** — the custom titlebar & menu strip shipped in PR #165 and is test-verified, but still needs a check on real Windows and Linux hardware ([plan](plans/43-custom-titlebar-windows-linux.md)).
- **Item 131 e2e flow** — advanced search operators shipped with unit tests but no e2e coverage yet ([plan](plans/131-search-operators.md)).

## Brainstorm round 5 (December 2026, fifth code-read against v0.11.0)
A fifth pass, after Waves 6–7 shipped (`main` at f750f84a, release v0.11.0). Each idea was checked against the code first, and anything that already ships was excluded rather than repeated: the FTS5 catalog index and semantic boost (`store/listing_index.go`, `api/semantic_boost.go`), the local-model download manager (Settings), the WAL + `busy_timeout` pragmas (`db/db.go`), the backup drill, the storage dashboard, the outbound-call catalog, quiet hours, and the weekly digest all exist.

**Optimizations**
- ★ **Batch analyze for Home** — Home's gap tip fires one `jobs.analyze` call per active job (up to 25 separate requests per Home refresh, `gapTip` in `app/renderer/views/home/home.js`); add a batch endpoint (`POST /v1/jobs/analyze-batch`) or cache per-listing analyses so a refresh is one round trip. Pure refactor, no behavior change.
- ★ **E2E CI sharding** — the Playwright suite is 98 spec files on a single ubuntu runner with `workers: 1` (`playwright.config.js`) and a 30-minute timeout; shard it across a CI matrix (one runner per shard, own window + backend) to cut wall-clock time and let the suite keep growing.
- **CSS split & dead-rule audit** — `v3.css` alone is 239 KB and the stylesheets total 572 KB (`app/renderer/styles/`); split per view or prune dead rules so first paint and theme switches stop paying for the whole catalog.
- **Cold-start budget** — nothing measures the launch path (backend spawn → migrations → first Home paint); add a startup-timing test in `app/tests` and a budget, because every added view widens it.

**New features**
- ★ **Instant search over your own data** — the catalog has an FTS5 index for semantic recall, but saved jobs and application history have no full-text index; add FTS5 over `jobs`/`applications` so "find that posting I saved last month" is instant and works offline.
- **Interview-stage auto-prep** — the round-1 backlog's standing unpromoted ★: moving an application to *Interviewing* auto-generates the prep pack (posting, tailored version used, company notes, question bank). Verified still unshipped — `api/interviews.go` only exposes a countdown; no stage-change hook builds a pack. Recommend promoting this rather than inventing a variant.
- **Link-domain sanity chip** — deterministic check of links inside a posting against the claimed company domain (lookalikes, free-mail application portals, URL shorteners) → warning chip with "why flagged"; pure string heuristics, no network, shares the red-flag mechanism of items 66/103/124.
- **Offline search queue** — a saved-search run started while offline queues and runs on reconnect with a "queued" badge; the offline banner (78) already detects the state and the scheduler (14) already runs in the background.

**Refinements**
- **Locale-aware money & dates** — several surfaces hardcode `en-US` and `$` (`app/renderer/js/listing.js`, `sankey.js`); with the de/fr/es/ja/pt/pl locales shipped (item 114), route currency and number formatting through `Intl` with the user's locale while keeping the source currency visible.
- **API contract reconciliation** — `backend/internal/api/server.go` serves 275 routes but still lists 8 in `unbuiltRoutePatterns` (resume/summary, connector fetch/import, greenhouse board CRUD, models/token); build, replace, or strike them from `docs/api.md` so the 501 list tells the truth.
- **Renderer module diet** — `job-parser.js` is 3,516 lines, `tracker.js` 1,907, `home.js` 1,085; split the hot views into per-panel modules (the `views/` tree already does this elsewhere) so diffs and tests stay small.