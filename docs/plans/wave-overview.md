# Wave overview tracker

**Purpose:** the sequencing of Fistbump's feature waves. Wave 1 (automation core) is shipped; the waves below are the path after it. Item numbers are kept stable so plan files and cross-references stay valid — shipped items are noted, not removed. Each item's scope, design, and acceptance criteria live in its own plan under `plans/`; this doc is only the wave grouping and the order. For what each feature *is*, see the [planned-features roadmap](../planned-features.md).

## Top priority — next up
Item 65 is the roadmap's top priority (user request, December 2026) and lands before the Wave 6 backlog and the Later items below. It has no wave dependency — it builds on the shipped offer comparison.

| # | Feature | Effort | Sequencing |
|---|---------|--------|------------|
| 65 | [Sankey diagram for salary breakdown](65-salary-breakdown-sankey.md): comp components → deductions → estimated net pay, side by side across 2–5 offers | M | **Top priority.** Builds on the shipped offer comparison (`POST /v1/cost/compare`); start anytime, no gate. **Shipped** — PR #102, merged as 87a17e5, including the Find tab's Visual/Numeric cost-section toggle. |

## Wave 1 — Automation core (shipped)

Items 14 (SSE event bus), 15 (notifications), 16 (auto-tailor queue), 17 (auto-save rules), 18 (start at login), 40 (Automations page), plus quick wins 20 (multi-location search), 26 (history UI & trends) and 28 (tailor keyboard loop). Progress and evidence: [wave-1-automation-core.md](wave-1-automation-core.md).

## Wave 2 — Search scope (shipped)

Item 23 (skill-first search), item 21 (posting currency handling) and item 19 (the iCIMS connector, closing the ATS gap the plan flagged) all shipped on `feat/wave2-search-scope`. Progress and evidence: [wave-2-search-scope.md](wave-2-search-scope.md).

| # | Feature | Effort | Sequencing |
|---|---------|--------|------------|
| 19 | [More ATS connectors](19-multi-ats-connectors.md): SmartRecruiters, iCIMS, Workable, Recruitee (hard tier later) | L | Start early and interleave. Independent per connector, so it's a background track, not a gate — don't let it sit in the queue. |
| 21 | [Posting currency handling](21-posting-currency-handling.md) (non-USD pay) | M | After or alongside 19. |
| 23 | [Skill-first search](23-skill-first-search.md) ("jobs that require Rust") | M | After or alongside 19. |

## Wave 3 — UX & AI feel (shipped; 43 awaits a hardware check)

| # | Feature | Effort | Sequencing |
|---|---------|--------|------------|
| 29 + 33 | [First-run setup wizard](29-first-run-wizard.md) + [hardware-aware model advice](33-hardware-model-advice.md) | M + S | Together: a better first-run experience for new users. **Shipped.** |
| 30 | [Streaming AI output](30-streaming-ai.md) | M | Perceived speed on the core loop. Note: doesn't strictly need Wave 1's SSE bus — SSE-from-llama-server is independent. **Shipped.** |
| 43 | [Custom titlebar & menu strip](43-custom-titlebar-windows-linux.md) | M | User-requested; can start anytime. Windows is already frameless with Mica + controls (only the menu strip is missing); Linux needs frameless parity; macOS gains only the Go menu. **Built; titlebar double-click added; awaiting a check on real Windows and Linux windows.** |

## Wave 4 — Tracker CRM (shipped)

Items 34 (application activity log), 37 (response-rate analytics), 35 (follow-up & thank-you drafts) and 36 (tracker CSV import) shipped on `feat/wave4-tracker-crm`. Progress and evidence: [wave-4-tracker-crm.md](wave-4-tracker-crm.md).

| # | Feature | Effort | Sequencing |
|---|---------|--------|------------|
| 34 | [Application activity log](34-application-activity-log.md) | M | Lands first; 37 is richer with it. |
| 37 | [Response-rate analytics](37-response-rate-analytics.md) (time series) | S | After 34. |
| 35 | [Follow-up & thank-you draft templates](35-follow-up-drafts.md) | S | Anytime, independent. |
| 36 | [Tracker CSV import](36-tracker-csv-import.md) | M | Anytime, independent. |

## Wave 5 — Fill-in (shipped)

Items 24 (cross-search dedupe awareness), 25 (company view drawer), 31 (resume version-to-version diff), 32 (native Anthropic & Gemini providers), 38 (full JSON export & import) and 39 (webhook / script hooks) shipped on `feat/wave5-fill-in`. Progress and evidence: [wave-5-fill-in.md](wave-5-fill-in.md).

[24 cross-search dedupe](24-cross-search-dedupe.md) ("seen in another search"), [25 company view](25-company-view.md) (every opening at one company across boards), [31 resume version-to-version diff](31-resume-version-diff.md) (shipped), [32 native Anthropic & Gemini providers](32-anthropic-gemini-providers.md), [38 full JSON export](38-json-export.md), [39 webhook / script hooks](39-webhook-hooks.md). Fill in as capacity allows.

## Wave 6 — Brainstorm backlog (proposed)
Items 44–64 from the December 2026 code-read brainstorm, planned with phases, build checkboxes, and acceptance criteria in [wave-6-roadmap.md](wave-6-roadmap.md). Not yet sequenced into delivery; promoting an item into a wave gives it its own `plans/NN-slug.md` plan file and a slot here.
## Wave 7 — Phase K + promotions (proposed)

Phase K is the only planned phase left: [41 market intelligence pack & signals](41-market-intelligence-signals.md) (L) → [42 adjacent-demand recommendations](42-adjacent-demand-recommendations.md) (M, gated by 41's pack and occupation mapping), followed by promotions 98+ from the unnumbered backlog. Sequencing, sub-phases, and build order: [wave-7-roadmap.md](wave-7-roadmap.md). Personal demand trends can ship earlier through the tracker (37) without waiting for the pack.

## Three deltas from the earlier ordering

These are the places this overview reorders relative to the earlier [planned-features roadmap](../planned-features.md) sequencing:

1. **26 pulled forward** — moved from the fill-in bucket to a Wave 1 parallel quick win. It's free backend-wise (the run-history endpoint already shipped) and feeds the trends narrative 41/42 build on. Landed in Wave 1.
2. **17 sequenced explicitly before 16** — the earlier order jumped 15+18 → 19 without placing 16/17. 17 is the cheaper silent-intake piece, so it lands first. In Wave 1, 17 shipped before 16.
3. **19 flagged start-early/parallel** — not step 4. An L-effort, dependency-free item delays everything if it sits in the queue; interleaving it keeps the critical path short. Applies to Wave 2.