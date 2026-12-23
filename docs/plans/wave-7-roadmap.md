# Wave 7 roadmap — Phase K (market intelligence) + first promotions

**Status:** proposed. Nothing here is committed work until an item is promoted into a wave and gets its own `plans/NN-slug.md` plan file (items 98+).
**Source:** `planned-features.md` (December 2026 brainstorm rounds 1–4) read against `main` at `f01a91b` (2026-12-23).
**Scope guard:** every item honors [PRODUCT.md](../../PRODUCT.md) — local-first by default, deterministic-first, opt-in AI with the user approving every word, and no listing scraping. Anything that leaves the machine is called out explicitly and is off by default.

## Why this is next

Verified against `main`, every numbered item is shipped except three:

| # | Feature | State |
|---|---------|-------|
| 41 | Market intelligence pack & signals | Planned — Phase K, effort L |
| 42 | Adjacent-demand recommendations | Planned — Phase K, effort M, **gated by 41** |
| 43 | Custom titlebar & menu strip | Built; awaiting a check on real Windows and Linux windows |

Items 14–40, 44–64 (Wave 6, Phases L–Q), 65, and 66–97 are all merged (e.g. Phase L in #104, 65 in #102, 96 in #160, 97 in #159). The next migration is **047** (`main` ends at `046_search_feedback.sql`).

So Wave 7 is not another brainstorm wave: it finishes the only planned phase left (K), then promotes the best unnumbered backlog ideas that the shipped foundations now make cheap.

## Phase K — Market intelligence (41 → 42)

Build 41 in its three planned sub-phases, in order; do not start 42 until 41's mapping and demand signals exist.

### 41.1 Pack + mapping — effort L (largest piece of the wave)
- [ ] Offline generation script (O*NET, BLS CES/JOLTS/OEWS/projections, Indeed CC-BY snapshot, H-1B aggregates) → versioned JSON, target < 5 MB, every entry labeled source + vintage.
- [ ] Deterministic posting → occupation mapping (O*NET sample titles + fit-engine skills); unmatched postings degrade gracefully, never forced.
- [ ] No runtime third-party call; the pack is a bundled snapshot.

### 41.2 Signals — effort M
- [ ] Seasonality hint on search results / job detail ("Education roles typically hire May–August").
- [ ] Demand line: own `saved_search_runs` counts first, sector index as fallback.
- [ ] Compensation line on job detail (OEWS median + YoY, COL-adjusted); enrich the offer-comparison dialog (65) with metro median.
- [ ] One line per surface, no dashboards; H-1B base-only skew labeled in the UI.

### 41.3 Refresh + polish — effort S
- [ ] Opt-in pack refresh via the existing model-download machinery, with progress + version label.
- [ ] i18n for signal strings (de/fr/es); locale-aware money/percent formatting.

### 42. Adjacent-demand recommendations — effort M
- [ ] Qualification: strong demand signal + compensation context + ≥ N postings at resume fit ≥ threshold, adjacency from the O*NET taxonomy.
- [ ] Nudge line with inline evidence and "why am I seeing this"; drill-through to a filtered search.
- [ ] Trust controls: max one nudge/week, per-occupation mute, "not now", Settings toggle default-off; stale signals (> 90 days) suppress.
- [ ] Migration **047**: `suggestion_mutes`. No change to search ranking.

**Phase K acceptance (from the 41/42 plan files):** pack < 5 MB with source + vintage on every figure; deterministic mapping with an honest unmapped path; nudges only when all three gates pass and never after a mute; `go test ./...`, `npm test`, and e2e cover mapping, signal rendering, refresh, caps, mute, and stale suppression.

## Parallel track — close the loose ends (no code gate)

- [ ] **43 hardware check:** verify the titlebar/menu strip on real Windows and Linux windows; only then mark 43 Done.
- [ ] **Docs drift:** the `plans/65`–`plans/97` headers still say "Built on branch …" though all are merged; `planned-features.md`'s merge-order section is stale (#105 is merged). Fix headers when each item's PR merges, as Wave 6 did.

## Promotions — next numbers 98+

Promote in this order; each gets its own `plans/NN-slug.md` before building. Pick by dependency on shipped foundations and impact/effort, not by brainstorm order.

| # | Feature | Effort | Why now |
|---|---------|--------|---------|
| 98 | Salary negotiation prep sheet | M | Needs 41's compensation data + shipped offer comparison (65) + local AI; counter range, script, leverage notes |
| 99 | Estimated pay band for silent postings | S | Needs 41's BLS/`cost` data; clearly labeled "estimated" |
| 100 | Offer decision tracker | M | Extends shipped offer comparison (65) and job-vs-job compare (83): expiration countdowns, decision deadlines, multi-offer matrix |
| 101 | Stalled-application alerts | S | Shipped notifications (15) + activity log (34): "3 applications stuck 21+ days" |
| 102 | Interview outcome & lessons journal | S | Shipped reflections (49) + prep pack; distinct from prep questions |
| 103 | Application deadline & portal notes | S | Shipped Home "what needs you" agenda (58); per-application portal link, deadline, "last touched" |
| 104 | Demo / sample-data mode | M | Shipped first-run wizard (29); clearly-marked scratch set, one-click clear, never mixed with real data |
| 105 | Commute / hybrid-fit filter | M | Shipped `places` package; filter by commute time and hybrid-days fit |
| 106 | Advanced search operators | M | No operator syntax exists today; Boolean / site / skill operators in the search bar |
| 107 | Multi-track / parallel job searches | L | No multi-track support exists; separate saved queries, results, and stats per track |

Deferred (still unnumbered, revisit after Wave 7): draft-learning loop, pipeline templates, quiet-company watchdog, reference manager, bullet quantifier, per-task model routing, role-family grouping, tracker import from sheets, timezone-safe interview scheduling, search query optimizer, company culture red-flag chips, "More like this", personal skill-gap trend, i18n expansion (ja/pt/pl), Pico tone & verbosity, customizable keyboard shortcuts, resume layout templates, mascot states, and the desktop-feel micro-audits (keyboard-depth, motion coverage, sound cues, theme/hover/focus).

## Suggested build order

1. **41.1 → 41.2 → 41.3** — the pack is the critical path; everything in 42 and 98–100 depends on it.
2. **42** — immediately after 41.2 (signals), not after 41.3 polish.
3. **101–103** in parallel with 41 (independent, S each, shipped foundations only).
4. **98–100** after 41.2.
5. **104–107** as capacity allows; 107 (L) interleaved, not gated.

## Definition of done (per item)

Every acceptance box in the item's plan file checked; `go test ./...`, `npm test`, and the Playwright `e2e` suite pass; migration (if any) numbered sequentially from 047; plan header updated to Shipped with the PR number when merged.
